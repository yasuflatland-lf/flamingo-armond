package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

func newTestAdminGate(isAdmin bool) *AdminGate {
	checker := &mockAdminChecker{isAdmin: isAdmin}
	return NewAdminGate(checker, testAdminReader{checker})
}

func masterCardgroup(id string) *domain.MasterCardgroup {
	now := time.Now().UTC()
	return &domain.MasterCardgroup{
		ID:        domain.MasterCardgroupID(id),
		Name:      domain.CardgroupName("Deck " + id),
		Status:    domain.MasterStatusDraft,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func TestMasterCatalog_AdminMaster_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(false))
	_, err := uc.AdminMaster(authedCtx("u1"), masterTestDeckID)
	assertForbidden(t, err, "admin only")
}

func TestMasterCatalog_AdminMaster_Unauthenticated(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(anonCtx(), masterTestDeckID)
	assertUnauthenticated(t, err)
}

func TestMasterCatalog_AdminMaster_Success_IncludesDraft(t *testing.T) {
	t.Parallel()
	draft := masterCardgroup(masterTestDeckID)
	repo := &mockMasterCatalogRepository{
		findByIDFn:    func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return draft, nil },
		countCardsRes: 42,
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	got, err := uc.AdminMaster(authedCtx("admin1"), masterTestDeckID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil || got.Master == nil {
		t.Fatalf("expected non-nil MasterWithCount, got %+v", got)
	}
	if got.Master.Status != domain.MasterStatusDraft {
		t.Fatalf("expected DRAFT deck, got %s", got.Master.Status)
	}
	if got.CardCount != 42 {
		t.Fatalf("expected CardCount 42, got %d", got.CardCount)
	}
}

func TestMasterCatalog_AdminMaster_NotFound(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{
		findByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return nil, repository.ErrNotFound },
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(authedCtx("admin1"), masterTestDeckID)
	assertValidationError(t, err, "id", "")
}

func TestMasterCatalog_AdminMaster_FindByIDInfraErrorWrapped(t *testing.T) {
	t.Parallel()
	boom := eris.New("db down")
	repo := &mockMasterCatalogRepository{
		findByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return nil, boom },
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(authedCtx("admin1"), masterTestDeckID)
	assertInternalChain(t, err, "usecase: master catalog: admin master")
}

func TestMasterCatalog_AdminMaster_CountCardsInfraErrorWrapped(t *testing.T) {
	t.Parallel()
	draft := masterCardgroup(masterTestDeckID)
	repo := &mockMasterCatalogRepository{
		findByIDFn:    func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return draft, nil },
		countCardsErr: eris.New("count down"),
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(authedCtx("admin1"), masterTestDeckID)
	assertInternalChain(t, err, "usecase: master catalog: admin master")
}

func TestMasterCatalog_AdminMaster_FindByID_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{
		findByIDFn: func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return nil, context.Canceled },
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(authedCtx("admin1"), masterTestDeckID)

	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestMasterCatalog_AdminMaster_CountCards_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	draft := masterCardgroup(masterTestDeckID)
	repo := &mockMasterCatalogRepository{
		findByIDFn:    func(domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return draft, nil },
		countCardsErr: context.Canceled,
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(authedCtx("admin1"), masterTestDeckID)

	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestMasterCatalog_CreateMaster_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(false))
	ctx := authedCtx("u1")
	_, err := uc.CreateMaster(ctx, CreateMasterInput{Name: "Deck"})
	var forbidden *ucerr.ForbiddenError
	require.ErrorAs(t, err, &forbidden)
}

func TestMasterCatalog_CreateMaster_InvalidNameValidation(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	out, err := uc.CreateMaster(ctx, CreateMasterInput{Name: "   "})
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.NotNil(t, out.Validation)
	require.Equal(t, "name", out.Validation.Field)
}

func TestMasterCatalog_CreateMaster_InvalidDescriptionValidation(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	tooLong := strings.Repeat("a", domain.DescriptionMax+1)
	out, err := uc.CreateMaster(ctx, CreateMasterInput{Name: "My Deck", Description: &tooLong})
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.NotNil(t, out.Validation)
	require.Equal(t, "description", out.Validation.Field)
}

func TestMasterCatalog_CreateMaster_StampsUTCInstant(t *testing.T) {
	t.Parallel()

	repo := &mockMasterCatalogRepository{}
	uc := NewMasterCatalogAdminUsecase(nil, repo, newTestAdminGate(true)).(*masterCatalogAdminUsecase)
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+9", 9*60*60))
	uc.clock = fixedClock{now: now}

	_, err := uc.CreateMaster(authedCtx("admin1"), CreateMasterInput{Name: "My Deck"})
	require.NoError(t, err)
	require.Len(t, repo.createCalls, 1)
	createdAt := repo.createCalls[0].CreatedAt
	require.True(t, createdAt.Equal(now), "expected instant %v, got %v", now, createdAt)
	require.Same(t, time.UTC, createdAt.Location(), "expected UTC, got %v", createdAt.Location())
}

func TestMasterCatalog_CreateMaster_Success(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	description := "Practice deck"
	starter := true
	sortOrder := 7
	out, err := uc.CreateMaster(ctx, CreateMasterInput{
		Name:             "My Deck",
		Description:      &description,
		IsDefaultStarter: &starter,
		SortOrder:        &sortOrder,
	})
	require.NoError(t, err)
	require.Nil(t, out.Validation)
	require.NotNil(t, out.Master)
	require.Equal(t, domain.MasterStatusDraft, out.Master.Status)
	require.Equal(t, 1, out.Master.Version)
	require.Len(t, repo.createCalls, 1)
	created := repo.createCalls[0]
	require.Equal(t, domain.CardgroupName("My Deck"), created.Name)
	require.Equal(t, &description, created.Description.Ptr())
	require.True(t, created.IsDefaultStarter, "expected IsDefaultStarter to be true")
	require.Equal(t, 7, created.SortOrder)
}

func TestMasterCatalog_UpdateMaster_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(false))
	ctx := authedCtx("u1")
	_, err := uc.UpdateMaster(ctx, masterTestDeckID, UpdateMasterInput{})
	var forbidden *ucerr.ForbiddenError
	require.ErrorAs(t, err, &forbidden)
}

func TestMasterCatalog_UpdateMaster_InvalidName(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	name := "   "
	out, err := uc.UpdateMaster(ctx, masterTestDeckID, UpdateMasterInput{Name: &name})
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.NotNil(t, out.Validation)
	require.Equal(t, "name", out.Validation.Field)
}

func TestMasterCatalog_UpdateMaster_InvalidDescription(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	tooLong := strings.Repeat("a", domain.DescriptionMax+1)
	out, err := uc.UpdateMaster(ctx, masterTestDeckID, UpdateMasterInput{Description: &tooLong})
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.NotNil(t, out.Validation)
	require.Equal(t, "description", out.Validation.Field)
}

func TestMasterCatalog_UpdateMaster_Success(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup(masterTestDeckID)
	newName := "Updated"
	description := "Updated description"
	starter := true
	sortOrder := 7
	repo := &mockMasterCatalogRepository{
		updateFn: func(_ domain.MasterCardgroupID, patch repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error) {
			require.Equal(t, new(domain.CardgroupName(newName)), patch.Name, "patch.Name")
			require.Equal(t, &description, patch.Description.Ptr(), "patch.Description")
			require.Equal(t, &starter, patch.IsDefaultStarter, "patch.IsDefaultStarter")
			require.Equal(t, &sortOrder, patch.SortOrder, "patch.SortOrder")
			return mcg, nil
		},
		countCardsTxFn: func(repository.Tx, domain.MasterCardgroupID) (int64, error) { return 5, nil },
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	out, err := uc.UpdateMaster(ctx, masterTestDeckID, UpdateMasterInput{
		Name:             &newName,
		Description:      &description,
		IsDefaultStarter: &starter,
		SortOrder:        &sortOrder,
	})
	require.NoError(t, err)
	require.Nil(t, out.Validation)
	require.NotNil(t, out.Master)
	require.Equal(t, int64(5), out.CardCount)
}

func TestMasterCatalog_UpdateMaster_NotFound(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	out, err := uc.UpdateMaster(ctx, masterTestDeckID, UpdateMasterInput{})
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.NotNil(t, out.Validation)
	require.Equal(t, "id", out.Validation.Field)
}

func TestMasterCatalog_PublishLifecycle_RequiresAdmin(t *testing.T) {
	t.Parallel()
	operations := []struct {
		name   string
		status domain.MasterCardgroupStatus
		call   func(MasterCatalogAdminUsecase, context.Context, string) error
	}{
		{
			name:   "publish",
			status: domain.MasterStatusDraft,
			call: func(uc MasterCatalogAdminUsecase, ctx context.Context, id string) error {
				_, err := uc.PublishMaster(ctx, id)
				return err
			},
		},
		{
			name:   "unpublish",
			status: domain.MasterStatusPublished,
			call: func(uc MasterCatalogAdminUsecase, ctx context.Context, id string) error {
				_, err := uc.UnpublishMaster(ctx, id)
				return err
			},
		},
	}
	for _, op := range operations {
		t.Run(op.name, func(t *testing.T) {
			for _, caller := range []struct {
				name    string
				ctx     context.Context
				isAdmin bool
			}{
				{name: "non-admin", ctx: authedCtx("u1")},
				{name: "anonymous", ctx: anonCtx(), isAdmin: true},
			} {
				t.Run(caller.name, func(t *testing.T) {
					mcg := masterCardgroup(masterTestDeckID)
					mcg.Status = op.status
					var lockCalls, saveCalls int
					repo := &mockMasterCatalogRepository{
						findByIDForUpdateTxFn: func(repository.Tx, domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
							lockCalls++
							return mcg, nil
						},
						countCardsTxFn: func(repository.Tx, domain.MasterCardgroupID) (int64, error) {
							return 1, nil
						},
						saveLifecycleTxFn: func(_ repository.Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error) {
							saveCalls++
							return m, nil
						},
					}
					uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(caller.isAdmin))

					err := op.call(uc, caller.ctx, string(mcg.ID))
					if caller.name == "anonymous" {
						require.ErrorIs(t, err, ucerr.ErrUnauthenticated)
					} else {
						var forbidden *ucerr.ForbiddenError
						require.ErrorAs(t, err, &forbidden)
					}
					require.Zero(t, lockCalls)
					require.Zero(t, saveCalls)
				})
			}
		})
	}
}

func TestMasterCatalog_PublishMaster_EmptyMasterRejected(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup(masterTestDeckID)
	mcg.Status = domain.MasterStatusPublished
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(_ repository.Tx, _ domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return mcg, nil },
		countCardsTxFn:        func(_ repository.Tx, _ domain.MasterCardgroupID) (int64, error) { return 0, nil },
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	out, err := uc.PublishMaster(authedCtx("admin1"), string(mcg.ID))
	require.NoError(t, err)
	require.True(t, out.EmptyMaster)
	require.Nil(t, out.Master)
}

func TestMasterCatalog_PublishMaster_EmptyMaster_DoesNotSave(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup(masterTestDeckID)
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(_ repository.Tx, _ domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return mcg, nil },
		countCardsTxFn:        func(_ repository.Tx, _ domain.MasterCardgroupID) (int64, error) { return 0, nil },
		saveLifecycleTxFn: func(_ repository.Tx, _ *domain.MasterCardgroup) (*domain.MasterCardgroup, error) {
			t.Fatal("SaveLifecycleTx called for an empty deck")
			return nil, nil
		},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	out, err := uc.PublishMaster(authedCtx("admin1"), string(mcg.ID))
	require.NoError(t, err)
	require.Equal(t, PublishMasterOutcome{EmptyMaster: true}, out)
	require.Equal(t, domain.MasterStatusDraft, mcg.Status)
	require.Equal(t, 1, mcg.Version)
}

func TestMasterCatalog_PublishMaster_Success(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup(masterTestDeckID)
	var saved *domain.MasterCardgroup
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(_ repository.Tx, _ domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return mcg, nil },
		countCardsTxFn:        func(_ repository.Tx, _ domain.MasterCardgroupID) (int64, error) { return 3, nil },
		saveLifecycleTxFn: func(_ repository.Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error) {
			require.Equal(t, domain.MasterStatusPublished, m.Status)
			require.Equal(t, 2, m.Version)
			fresh := *m
			fresh.UpdatedAt = m.UpdatedAt.Add(time.Second)
			saved = &fresh
			return saved, nil
		},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	out, err := uc.PublishMaster(authedCtx("admin1"), string(mcg.ID))
	require.NoError(t, err)
	require.False(t, out.EmptyMaster)
	require.NotNil(t, saved)
	require.Same(t, saved, out.Master)
	require.Equal(t, int64(3), out.CardCount)
}

func TestMasterCatalog_PublishMaster_CountsOnLockedTx(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup(masterTestDeckID)
	tx := &fakeTx{}
	var calls []string
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(gotTx repository.Tx, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error) {
			require.Same(t, tx, gotTx)
			require.Equal(t, mcg.ID, id)
			calls = append(calls, "find")
			return mcg, nil
		},
		countCardsTxFn: func(gotTx repository.Tx, id domain.MasterCardgroupID) (int64, error) {
			require.Same(t, tx, gotTx)
			require.Equal(t, mcg.ID, id)
			calls = append(calls, "count")
			return 1, nil
		},
		saveLifecycleTxFn: func(gotTx repository.Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error) {
			require.Same(t, tx, gotTx)
			require.Same(t, mcg, m)
			calls = append(calls, "save")
			return m, nil
		},
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	uc.MasterCatalogAdminUsecase.(*masterCatalogAdminUsecase).tx = func(_ context.Context, fn func(repository.Tx) error) error {
		return fn(tx)
	}

	_, err := uc.PublishMaster(authedCtx("admin1"), string(mcg.ID))
	require.NoError(t, err)
	require.Equal(t, []string{"find", "count", "save"}, calls)
}

func TestMasterCatalog_UnpublishMaster_Success(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup(masterTestDeckID)
	mcg.Status = domain.MasterStatusPublished
	mcg.Version = 3
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(_ repository.Tx, _ domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return mcg, nil },
		saveLifecycleTxFn:     func(_ repository.Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error) { return m, nil },
		countCardsTxFn:        func(_ repository.Tx, _ domain.MasterCardgroupID) (int64, error) { return 7, nil },
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	result, err := uc.UnpublishMaster(authedCtx("admin1"), string(mcg.ID))
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, domain.MasterStatusDraft, result.Master.Status)
	require.Equal(t, 3, result.Master.Version)
	require.Equal(t, int64(7), result.CardCount)
}

func TestMasterCatalog_UnpublishMaster_NotFound(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	_, err := uc.UnpublishMaster(ctx, masterTestDeckID)
	var ve *ucerr.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "id", ve.Field)
}

func TestMasterCatalog_DeleteMaster_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(false))
	ctx := authedCtx("u1")
	err := uc.DeleteMaster(ctx, masterTestDeckID)
	var forbidden *ucerr.ForbiddenError
	require.ErrorAs(t, err, &forbidden)
}

func TestMasterCatalog_DeleteMaster_Success(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{deleteErr: nil}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	err := uc.DeleteMaster(ctx, masterTestDeckID)
	require.NoError(t, err)
}

func TestMasterCatalog_DeleteMaster_NotFound(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{deleteErr: repository.ErrNotFound}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	err := uc.DeleteMaster(ctx, masterTestDeckID)
	var ve *ucerr.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "id", ve.Field)
}

func TestMasterCatalog_ListAdminConnection_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(false))
	ctx := authedCtx("u1")
	_, err := uc.ListAdminConnection(ctx, MasterCatalogConnectionInput{})
	var forbidden *ucerr.ForbiddenError
	require.ErrorAs(t, err, &forbidden)
}

func TestMasterCatalog_ListAdminConnection_ReturnsPage(t *testing.T) {
	t.Parallel()
	items := []*repository.MasterCatalogItem{
		{Cardgroup: masterCardgroup("a"), CardCount: 2},
		{Cardgroup: masterCardgroup("b"), CardCount: 0},
	}
	repo := &mockMasterCatalogRepository{
		findPageAnyStatusTotal: 2,
		findPageAnyStatus:      items,
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	out, err := uc.ListAdminConnection(ctx, MasterCatalogConnectionInput{
		First: intPtr(10),
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), mustCountTotal(t, out.CountTotal))
	require.Len(t, out.Items, 2)
}

func TestMasterCatalog_PublishMaster_NotFound(t *testing.T) {
	t.Parallel()
	uc := newMasterCatalogUsecasesForTest(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	out, err := uc.PublishMaster(authedCtx("admin1"), masterTestDeckID)
	var ve *ucerr.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "id", ve.Field)
	require.Zero(t, out)
}

func TestMasterCatalog_UpdateMaster_CountCardsErrorAfterUpdate(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup(masterTestDeckID)
	sentinel := eris.New("count cards failure")
	repo := &mockMasterCatalogRepository{
		updateFn: func(_ domain.MasterCardgroupID, _ repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error) {
			return mcg, nil
		},
		countCardsTxFn: func(repository.Tx, domain.MasterCardgroupID) (int64, error) { return 0, sentinel },
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	newName := "New name"
	out, err := uc.UpdateMaster(ctx, masterTestDeckID, UpdateMasterInput{Name: &newName})
	require.Error(t, err)
	require.True(t, errors.Is(err, sentinel))
	require.Zero(t, out.CardCount)
	require.Nil(t, out.Master)
}

func TestMasterCatalog_PublishMaster_CountCardsError(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup(masterTestDeckID)
	sentinel := eris.New("count boom")
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(_ repository.Tx, _ domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return mcg, nil },
		countCardsTxFn:        func(_ repository.Tx, _ domain.MasterCardgroupID) (int64, error) { return 0, sentinel },
	}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	out, err := uc.PublishMaster(authedCtx("admin1"), string(mcg.ID))
	require.ErrorIs(t, err, sentinel)
	require.EqualError(t, err, "usecase: master catalog: publish master: count cards: count boom")
	require.Zero(t, out)
}

func TestMasterCatalog_AdminWrites_PropagateCancelled(t *testing.T) {
	t.Parallel()
	draft := masterCardgroup(masterTestDeckID)
	published := masterCardgroup(masterTestDeckID)
	published.Status = domain.MasterStatusPublished
	tests := []struct {
		name string
		repo mockMasterCatalogRepository
		call func(context.Context, MasterCatalogAdminUsecase) error
	}{
		{
			name: "create",
			repo: mockMasterCatalogRepository{createErr: context.Canceled},
			call: func(ctx context.Context, uc MasterCatalogAdminUsecase) error {
				_, err := uc.CreateMaster(ctx, CreateMasterInput{Name: "My Deck"})
				return err
			},
		},
		{
			name: "update count cards",
			repo: mockMasterCatalogRepository{
				updateFn: func(domain.MasterCardgroupID, repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error) {
					return draft, nil
				},
				countCardsTxFn: func(repository.Tx, domain.MasterCardgroupID) (int64, error) { return 0, context.Canceled },
			},
			call: func(ctx context.Context, uc MasterCatalogAdminUsecase) error {
				_, err := uc.UpdateMaster(ctx, masterTestDeckID, UpdateMasterInput{})
				return err
			},
		},
		{
			name: "publish count cards",
			repo: mockMasterCatalogRepository{
				findByIDForUpdateTxFn: func(repository.Tx, domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return draft, nil },
				countCardsTxFn:        func(repository.Tx, domain.MasterCardgroupID) (int64, error) { return 0, context.Canceled },
			},
			call: func(ctx context.Context, uc MasterCatalogAdminUsecase) error {
				_, err := uc.PublishMaster(ctx, masterTestDeckID)
				return err
			},
		},
		{
			name: "unpublish count cards",
			repo: mockMasterCatalogRepository{
				findByIDForUpdateTxFn: func(repository.Tx, domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return published, nil },
				saveLifecycleTxFn:     func(_ repository.Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error) { return m, nil },
				countCardsTxFn:        func(repository.Tx, domain.MasterCardgroupID) (int64, error) { return 0, context.Canceled },
			},
			call: func(ctx context.Context, uc MasterCatalogAdminUsecase) error {
				_, err := uc.UnpublishMaster(ctx, masterTestDeckID)
				return err
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := newMasterCatalogUsecasesForTest(nil, &tt.repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
			err := tt.call(authedCtx("admin1"), uc)

			assertCancelled(t, err)
			require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
		})
	}
}

func testMasterCatalogAdminWrites(t *testing.T, admin bool) {
	t.Helper()
	for _, tc := range []struct {
		op   string
		want []string
	}{
		{"create", []string{"CreateTx"}},
		{"update", []string{"UpdateTx", "CountCardsTx"}},
		{"publish", []string{"FindByIDForUpdateTx", "CountCardsTx", "SaveLifecycleTx"}},
		{"unpublish", []string{"FindByIDForUpdateTx", "SaveLifecycleTx", "CountCardsTx"}},
		{"delete", []string{"DeleteTx"}},
	} {
		t.Run(tc.op, func(t *testing.T) {
			caller := &callerTxStub{t: t, tx: &fakeTx{}, admin: admin}
			checker := &adminAuthChecker{admins: map[string]bool{"caller": true}}
			m := masterCardgroup(masterTestDeckID)
			if tc.op == "unpublish" {
				m.Status = domain.MasterStatusPublished
			}
			repo := &mockMasterCatalogRepository{
				updateFn: func(domain.MasterCardgroupID, repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error) {
					return m, nil
				},
				findByIDForUpdateTxFn: func(repository.Tx, domain.MasterCardgroupID) (*domain.MasterCardgroup, error) { return m, nil },
				countCardsTxFn:        func(repository.Tx, domain.MasterCardgroupID) (int64, error) { return 2, nil },
				saveLifecycleTxFn:     func(_ repository.Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error) { return m, nil },
			}
			uc := NewMasterCatalogAdminUsecase(caller.run, repo, NewAdminGate(checker, caller))
			ctx := authedCtx("caller")
			var err error
			switch tc.op {
			case "create":
				_, err = uc.CreateMaster(ctx, CreateMasterInput{Name: "Deck"})
			case "update":
				_, err = uc.UpdateMaster(ctx, string(m.ID), UpdateMasterInput{})
			case "publish":
				_, err = uc.PublishMaster(ctx, string(m.ID))
			case "unpublish":
				_, err = uc.UnpublishMaster(ctx, string(m.ID))
			case "delete":
				err = uc.DeleteMaster(ctx, string(m.ID))
			}
			require.Equal(t, 1, checker.calls)
			require.Equal(t, []string{"lock", "read"}, caller.calls)
			if !admin {
				assertForbidden(t, err, "admin only")
				require.Empty(t, repo.operations)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, repo.operations)
			require.Len(t, repo.txs, len(tc.want))
			for _, tx := range repo.txs {
				require.Same(t, caller.tx, tx)
			}
		})
	}
}

func TestMasterCatalog_AdminWrites_CallerDemotedBeforeLock_Forbidden(t *testing.T) {
	testMasterCatalogAdminWrites(t, false)
}

func TestMasterCatalog_AdminWrites_UseTheGateTransaction(t *testing.T) {
	testMasterCatalogAdminWrites(t, true)
}

func TestMasterCatalog_CreateUpdate_RoleCheckFailure_NotClassifiedAsRepositoryError(t *testing.T) {
	for _, op := range []string{"create", "update"} {
		t.Run(op, func(t *testing.T) {
			caller := &callerTxStub{t: t, tx: &fakeTx{}, lockErr: repository.ErrNotFound}
			checker := &adminAuthChecker{admins: map[string]bool{"caller": true}}
			repo := &mockMasterCatalogRepository{}
			uc := NewMasterCatalogAdminUsecase(caller.run, repo, NewAdminGate(checker, caller))
			ctx := authedCtx("caller")
			var validation *InputValidationInfo
			var err error
			switch op {
			case "create":
				var out CreateMasterOutcome
				out, err = uc.CreateMaster(ctx, CreateMasterInput{Name: "Deck"})
				validation = out.Validation
			case "update":
				var out UpdateMasterOutcome
				out, err = uc.UpdateMaster(ctx, masterTestDeckID, UpdateMasterInput{})
				validation = out.Validation
			}
			require.ErrorContains(t, err, "usecase: master catalog: "+op+" master: tx")
			require.Nil(t, validation)
			require.Equal(t, []string{"lock"}, caller.calls)
			require.Empty(t, repo.operations)
		})
	}
}

func TestMasterCatalog_UpdateMaster_CountsCardsOnTheWriteTransaction(t *testing.T) {
	caller := &callerTxStub{t: t, tx: &fakeTx{}, admin: true}
	repo := &mockMasterCatalogRepository{
		updateFn: func(domain.MasterCardgroupID, repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error) {
			return masterCardgroup(masterTestDeckID), nil
		},
		countCardsTxFn: func(tx repository.Tx, id domain.MasterCardgroupID) (int64, error) {
			require.Equal(t, domain.MasterCardgroupID(masterTestDeckID), id)
			return 7, nil
		},
		countCardsErr: errors.New("unexpected pool read"),
	}
	uc := NewMasterCatalogAdminUsecase(caller.run, repo, newTestAdminGate(true))
	out, err := uc.UpdateMaster(authedCtx("caller"), masterTestDeckID, UpdateMasterInput{})
	require.NoError(t, err)
	require.Equal(t, int64(7), out.CardCount)
	require.Equal(t, []string{"UpdateTx", "CountCardsTx"}, repo.operations)
	require.Same(t, caller.tx, repo.txs[0])
	require.Same(t, repo.txs[0], repo.txs[1])
}

func TestMasterCatalog_CreateMaster_DuplicateName_Validation(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{createErr: repository.ErrMasterCardgroupDuplicateName}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))

	out, err := uc.CreateMaster(authedCtx("admin1"), CreateMasterInput{Name: "Deck"})
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.Equal(t, &InputValidationInfo{Field: "name", Message: "master cardgroup name already exists"}, out.Validation)
}

func TestMasterCatalog_UpdateMaster_DuplicateName_Validation(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{updateFn: func(domain.MasterCardgroupID, repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error) {
		return nil, repository.ErrMasterCardgroupDuplicateName
	}}
	uc := newMasterCatalogUsecasesForTest(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	name := "Deck"
	out, err := uc.UpdateMaster(authedCtx("admin1"), masterTestDeckID, UpdateMasterInput{Name: &name})
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.Equal(t, &InputValidationInfo{Field: "name", Message: "master cardgroup name already exists"}, out.Validation)
}

func TestAdminMaster_MalformedID_NotFound(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		repo := &mockMasterCatalogRepository{}
		uc := NewMasterCatalogAdminUsecase(run, repo, newTestAdminGate(true))
		out, err := uc.AdminMaster(authedCtx("admin1"), id)
		assertValidationError(t, err, "id", "master cardgroup not found")
		require.Zero(t, out)
		require.Zero(t, repo.deckReadCalls)
		require.Empty(t, repo.operations)
		require.Zero(t, *calls)
	}
}

func TestUpdateMaster_MalformedID_NotFoundValidation(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		repo := &mockMasterCatalogRepository{}
		uc := NewMasterCatalogAdminUsecase(run, repo, newTestAdminGate(true))
		out, err := uc.UpdateMaster(authedCtx("admin1"), id, UpdateMasterInput{Name: ptr("valid")})
		require.NoError(t, err)
		require.Equal(t, UpdateMasterOutcome{Validation: NewInputValidationInfo("id", "master cardgroup not found")}, out)
		require.Zero(t, repo.deckReadCalls)
		require.Empty(t, repo.operations)
		require.Zero(t, *calls)
	}
}

func TestUpdateMaster_InvalidName_ReportedBeforeMalformedID(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		repo := &mockMasterCatalogRepository{}
		uc := NewMasterCatalogAdminUsecase(run, repo, newTestAdminGate(true))
		out, err := uc.UpdateMaster(authedCtx("admin1"), id, UpdateMasterInput{Name: ptr(" ")})
		require.NoError(t, err)
		require.NotNil(t, out.Validation)
		require.Equal(t, "name", out.Validation.Field)
		require.Zero(t, repo.deckReadCalls)
		require.Empty(t, repo.operations)
		require.Zero(t, *calls)
	}
}

func TestPublishMaster_MalformedID_NotFound_NoTransaction(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		repo := &mockMasterCatalogRepository{}
		uc := NewMasterCatalogAdminUsecase(run, repo, newTestAdminGate(true))
		out, err := uc.PublishMaster(authedCtx("admin1"), id)
		assertValidationError(t, err, "id", "master cardgroup not found")
		require.Zero(t, out)
		require.Zero(t, repo.deckReadCalls)
		require.Empty(t, repo.operations)
		require.Zero(t, *calls)
	}
}

func TestUnpublishMaster_MalformedID_NotFound_NoTransaction(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		repo := &mockMasterCatalogRepository{}
		uc := NewMasterCatalogAdminUsecase(run, repo, newTestAdminGate(true))
		out, err := uc.UnpublishMaster(authedCtx("admin1"), id)
		assertValidationError(t, err, "id", "master cardgroup not found")
		require.Zero(t, out)
		require.Zero(t, repo.deckReadCalls)
		require.Empty(t, repo.operations)
		require.Zero(t, *calls)
	}
}

func TestDeleteMaster_MalformedID_NotFound(t *testing.T) {
	t.Parallel()
	for _, id := range malformedMasterIDs() {
		run, calls := dictTxRunner()
		repo := &mockMasterCatalogRepository{}
		uc := NewMasterCatalogAdminUsecase(run, repo, newTestAdminGate(true))
		err := uc.DeleteMaster(authedCtx("admin1"), id)
		assertValidationError(t, err, "id", "master cardgroup not found")
		require.Zero(t, repo.deckReadCalls)
		require.Empty(t, repo.operations)
		require.Zero(t, *calls)
	}
}
