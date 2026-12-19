package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

// newTestAdminGate builds an AdminGate backed by a mockAdminChecker (defined in
// helpers_test.go). Tests that exercise admin-gated methods use this to control
// whether the caller is treated as an admin.
func newTestAdminGate(isAdmin bool) *AdminGate {
	return NewAdminGate(&mockAdminChecker{isAdmin: isAdmin})
}

// masterCardgroup returns a minimal *domain.MasterCardgroup for test assertions.
func masterCardgroup(id string) *domain.MasterCardgroup {
	now := time.Now().UTC()
	return &domain.MasterCardgroup{
		ID:        id,
		Name:      domain.CardgroupName("Deck " + id),
		Status:    domain.MasterStatusDraft,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// ---------------------------------------------------------------------------
// AdminMaster
// ---------------------------------------------------------------------------

func TestMasterCatalog_AdminMaster_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(false))
	_, err := uc.AdminMaster(authedCtx("u1"), "id-1")
	assertForbidden(t, err, "admin only")
}

func TestMasterCatalog_AdminMaster_Unauthenticated(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(anonCtx(), "id-1")
	assertUnauthenticated(t, err)
}

func TestMasterCatalog_AdminMaster_Success_IncludesDraft(t *testing.T) {
	t.Parallel()
	draft := masterCardgroup("id-1")
	repo := &mockMasterCatalogRepository{
		findByIDFn:    func(string) (*domain.MasterCardgroup, error) { return draft, nil },
		countCardsRes: 42,
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	got, err := uc.AdminMaster(authedCtx("admin1"), "id-1")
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
		findByIDFn: func(string) (*domain.MasterCardgroup, error) { return nil, repository.ErrNotFound },
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(authedCtx("admin1"), "missing")
	assertValidationError(t, err, "id", "")
}

func TestMasterCatalog_AdminMaster_FindByIDInfraErrorWrapped(t *testing.T) {
	t.Parallel()
	boom := eris.New("db down")
	repo := &mockMasterCatalogRepository{
		findByIDFn: func(string) (*domain.MasterCardgroup, error) { return nil, boom },
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(authedCtx("admin1"), "id-1")
	assertInternalChain(t, err, "usecase: master catalog: admin master")
}

func TestMasterCatalog_AdminMaster_CountCardsInfraErrorWrapped(t *testing.T) {
	t.Parallel()
	draft := masterCardgroup("id-1")
	repo := &mockMasterCatalogRepository{
		findByIDFn:    func(string) (*domain.MasterCardgroup, error) { return draft, nil },
		countCardsErr: eris.New("count down"),
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(authedCtx("admin1"), "id-1")
	assertInternalChain(t, err, "usecase: master catalog: admin master")
}

func TestMasterCatalog_AdminMaster_FindByID_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{
		findByIDFn: func(string) (*domain.MasterCardgroup, error) { return nil, context.Canceled },
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(authedCtx("admin1"), "id-1")

	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

func TestMasterCatalog_AdminMaster_CountCards_PropagatesCancelled(t *testing.T) {
	t.Parallel()
	draft := masterCardgroup("id-1")
	repo := &mockMasterCatalogRepository{
		findByIDFn:    func(string) (*domain.MasterCardgroup, error) { return draft, nil },
		countCardsErr: context.Canceled,
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	_, err := uc.AdminMaster(authedCtx("admin1"), "id-1")

	assertCancelled(t, err)
	require.Equal(t, context.Canceled, err, "expected unwrapped context.Canceled, got %v", err)
}

// ---------------------------------------------------------------------------
// CreateMaster
// ---------------------------------------------------------------------------

func TestMasterCatalog_CreateMaster_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(false))
	ctx := authedCtx("u1")
	_, err := uc.CreateMaster(ctx, CreateMasterInput{Name: "Deck"})
	var forbidden *ucerr.ForbiddenError
	require.ErrorAs(t, err, &forbidden)
}

func TestMasterCatalog_CreateMaster_InvalidNameValidation(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	out, err := uc.CreateMaster(ctx, CreateMasterInput{Name: "   "}) // empty after trim
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.NotNil(t, out.Validation)
	require.Equal(t, "name", out.Validation.Field)
}

func TestMasterCatalog_CreateMaster_InvalidDescriptionValidation(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	tooLong := strings.Repeat("a", domain.DescriptionMax+1)
	out, err := uc.CreateMaster(ctx, CreateMasterInput{Name: "My Deck", Description: &tooLong})
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.NotNil(t, out.Validation)
	require.Equal(t, "description", out.Validation.Field)
}

func TestMasterCatalog_CreateMaster_Success(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	out, err := uc.CreateMaster(ctx, CreateMasterInput{Name: "My Deck"})
	require.NoError(t, err)
	require.Nil(t, out.Validation)
	require.NotNil(t, out.Master)
	require.Equal(t, domain.MasterStatusDraft, out.Master.Status)
	require.Equal(t, 1, out.Master.Version)
	require.Len(t, repo.createCalls, 1)
}

// ---------------------------------------------------------------------------
// UpdateMaster
// ---------------------------------------------------------------------------

func TestMasterCatalog_UpdateMaster_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(false))
	ctx := authedCtx("u1")
	_, err := uc.UpdateMaster(ctx, "some-id", UpdateMasterInput{})
	var forbidden *ucerr.ForbiddenError
	require.ErrorAs(t, err, &forbidden)
}

func TestMasterCatalog_UpdateMaster_InvalidName(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	name := "   "
	out, err := uc.UpdateMaster(ctx, "some-id", UpdateMasterInput{Name: &name})
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.NotNil(t, out.Validation)
	require.Equal(t, "name", out.Validation.Field)
}

func TestMasterCatalog_UpdateMaster_InvalidDescription(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	tooLong := strings.Repeat("a", domain.DescriptionMax+1)
	out, err := uc.UpdateMaster(ctx, "some-id", UpdateMasterInput{Description: &tooLong})
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.NotNil(t, out.Validation)
	require.Equal(t, "description", out.Validation.Field)
}

func TestMasterCatalog_UpdateMaster_Success(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup("id-1")
	repo := &mockMasterCatalogRepository{
		updateFn: func(_ string, _ repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error) {
			return mcg, nil
		},
		countCardsRes: 5,
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	newName := "Updated"
	out, err := uc.UpdateMaster(ctx, "id-1", UpdateMasterInput{Name: &newName})
	require.NoError(t, err)
	require.Nil(t, out.Validation)
	require.NotNil(t, out.Master)
	require.Equal(t, int64(5), out.CardCount)
}

func TestMasterCatalog_UpdateMaster_NotFound(t *testing.T) {
	t.Parallel()
	// updateFn defaults to returning ErrNotFound when nil in mock.
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	out, err := uc.UpdateMaster(ctx, "missing", UpdateMasterInput{})
	require.NoError(t, err)
	require.Nil(t, out.Master)
	require.NotNil(t, out.Validation)
	require.Equal(t, "id", out.Validation.Field)
}

// ---------------------------------------------------------------------------
// PublishMaster
// ---------------------------------------------------------------------------

func TestMasterCatalog_PublishLifecycle_RequiresAdmin(t *testing.T) {
	t.Parallel()
	operations := []struct {
		name   string
		status domain.MasterCardgroupStatus
		call   func(MasterCatalogUsecase, context.Context, string) error
	}{
		{
			name:   "publish",
			status: domain.MasterStatusDraft,
			call: func(uc MasterCatalogUsecase, ctx context.Context, id string) error {
				_, err := uc.PublishMaster(ctx, id)
				return err
			},
		},
		{
			name:   "unpublish",
			status: domain.MasterStatusPublished,
			call: func(uc MasterCatalogUsecase, ctx context.Context, id string) error {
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
					mcg := masterCardgroup("id-1")
					mcg.Status = op.status
					var lockCalls, saveCalls int
					repo := &mockMasterCatalogRepository{
						findByIDForUpdateTxFn: func(repository.Tx, string) (*domain.MasterCardgroup, error) {
							lockCalls++
							return mcg, nil
						},
						countCardsTxFn: func(repository.Tx, string) (int64, error) {
							return 1, nil
						},
						saveLifecycleTxFn: func(_ repository.Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error) {
							saveCalls++
							return m, nil
						},
					}
					uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(caller.isAdmin))

					err := op.call(uc, caller.ctx, mcg.ID)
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
	mcg := masterCardgroup("id-1")
	mcg.Status = domain.MasterStatusPublished
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(_ repository.Tx, _ string) (*domain.MasterCardgroup, error) { return mcg, nil },
		countCardsTxFn:        func(_ repository.Tx, _ string) (int64, error) { return 0, nil },
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	out, err := uc.PublishMaster(authedCtx("admin1"), mcg.ID)
	require.NoError(t, err)
	require.True(t, out.EmptyMaster)
	require.Nil(t, out.Master)
}

func TestMasterCatalog_PublishMaster_EmptyMaster_DoesNotSave(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup("id-1")
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(_ repository.Tx, _ string) (*domain.MasterCardgroup, error) { return mcg, nil },
		countCardsTxFn:        func(_ repository.Tx, _ string) (int64, error) { return 0, nil },
		saveLifecycleTxFn: func(_ repository.Tx, _ *domain.MasterCardgroup) (*domain.MasterCardgroup, error) {
			t.Fatal("SaveLifecycleTx called for an empty deck")
			return nil, nil
		},
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	out, err := uc.PublishMaster(authedCtx("admin1"), mcg.ID)
	require.NoError(t, err)
	require.Equal(t, PublishMasterOutcome{EmptyMaster: true}, out)
	require.Equal(t, domain.MasterStatusDraft, mcg.Status)
	require.Equal(t, 1, mcg.Version)
}

func TestMasterCatalog_PublishMaster_Success(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup("id-1")
	var saved *domain.MasterCardgroup
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(_ repository.Tx, _ string) (*domain.MasterCardgroup, error) { return mcg, nil },
		countCardsTxFn:        func(_ repository.Tx, _ string) (int64, error) { return 3, nil },
		saveLifecycleTxFn: func(_ repository.Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error) {
			require.Equal(t, domain.MasterStatusPublished, m.Status)
			require.Equal(t, 2, m.Version)
			fresh := *m
			fresh.UpdatedAt = m.UpdatedAt.Add(time.Second)
			saved = &fresh
			return saved, nil
		},
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	out, err := uc.PublishMaster(authedCtx("admin1"), mcg.ID)
	require.NoError(t, err)
	require.False(t, out.EmptyMaster)
	require.NotNil(t, saved)
	require.Same(t, saved, out.Master)
	require.Equal(t, int64(3), out.CardCount)
}

func TestMasterCatalog_PublishMaster_CountsOnLockedTx(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup("id-1")
	tx := &gorm.DB{}
	var calls []string
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(gotTx repository.Tx, id string) (*domain.MasterCardgroup, error) {
			require.Same(t, tx, gotTx)
			require.Equal(t, mcg.ID, id)
			calls = append(calls, "find")
			return mcg, nil
		},
		countCardsTxFn: func(gotTx repository.Tx, id string) (int64, error) {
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
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	uc.(*masterCatalogUsecase).tx = func(_ context.Context, fn func(repository.Tx) error) error {
		return fn(tx)
	}

	_, err := uc.PublishMaster(authedCtx("admin1"), mcg.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"find", "count", "save"}, calls)
}

// ---------------------------------------------------------------------------
// UnpublishMaster
// ---------------------------------------------------------------------------

func TestMasterCatalog_UnpublishMaster_Success(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup("id-1")
	mcg.Status = domain.MasterStatusPublished
	mcg.Version = 3
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(_ repository.Tx, _ string) (*domain.MasterCardgroup, error) { return mcg, nil },
		saveLifecycleTxFn:     func(_ repository.Tx, m *domain.MasterCardgroup) (*domain.MasterCardgroup, error) { return m, nil },
		countCardsTxFn:        func(_ repository.Tx, _ string) (int64, error) { return 7, nil },
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	result, err := uc.UnpublishMaster(authedCtx("admin1"), mcg.ID)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, domain.MasterStatusDraft, result.Master.Status)
	require.Equal(t, 3, result.Master.Version)
	require.Equal(t, int64(7), result.CardCount)
}

func TestMasterCatalog_UnpublishMaster_NotFound(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	_, err := uc.UnpublishMaster(ctx, "missing")
	// lowerValidationInfo converts the not-found info into a *ucerr.ValidationError.
	var ve *ucerr.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "id", ve.Field)
}

// ---------------------------------------------------------------------------
// DeleteMaster
// ---------------------------------------------------------------------------

func TestMasterCatalog_DeleteMaster_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(false))
	ctx := authedCtx("u1")
	err := uc.DeleteMaster(ctx, "some-id")
	var forbidden *ucerr.ForbiddenError
	require.ErrorAs(t, err, &forbidden)
}

func TestMasterCatalog_DeleteMaster_Success(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{deleteErr: nil}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	err := uc.DeleteMaster(ctx, "some-id")
	require.NoError(t, err)
}

func TestMasterCatalog_DeleteMaster_NotFound(t *testing.T) {
	t.Parallel()
	repo := &mockMasterCatalogRepository{deleteErr: repository.ErrNotFound}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	err := uc.DeleteMaster(ctx, "some-id")
	var ve *ucerr.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "id", ve.Field)
}

// ---------------------------------------------------------------------------
// ListAdminConnection
// ---------------------------------------------------------------------------

func TestMasterCatalog_ListAdminConnection_NonAdminForbidden(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(false))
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
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	out, err := uc.ListAdminConnection(ctx, MasterCatalogConnectionInput{
		First: intPtr(10),
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), out.TotalCount)
	require.Len(t, out.Items, 2)
}

// ---------------------------------------------------------------------------
// NilAdminGate constructor panic
// ---------------------------------------------------------------------------

func TestNewMasterCatalogUsecase_NilAdminGatePanics(t *testing.T) {
	t.Parallel()
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic on nil adminGate")
		}
	}()
	NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, nil)
}

// ---------------------------------------------------------------------------
// PublishMaster not-found
// ---------------------------------------------------------------------------

func TestMasterCatalog_PublishMaster_NotFound(t *testing.T) {
	t.Parallel()
	uc := NewMasterCatalogUsecase(nil, &mockMasterCatalogRepository{}, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	out, err := uc.PublishMaster(authedCtx("admin1"), "missing-id")
	var ve *ucerr.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "id", ve.Field)
	require.Zero(t, out)
}

// ---------------------------------------------------------------------------
// UpdateMaster CountCards error after successful Update
// ---------------------------------------------------------------------------

func TestMasterCatalog_UpdateMaster_CountCardsErrorAfterUpdate(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup("id-1")
	sentinel := eris.New("count cards failure")
	repo := &mockMasterCatalogRepository{
		updateFn: func(_ string, _ repository.MasterCardgroupUpdate) (*domain.MasterCardgroup, error) {
			return mcg, nil
		},
		countCardsErr: sentinel,
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	ctx := authedCtx("admin1")
	newName := "New name"
	out, err := uc.UpdateMaster(ctx, "id-1", UpdateMasterInput{Name: &newName})
	require.Error(t, err)
	require.True(t, errors.Is(err, sentinel))
	require.Zero(t, out.CardCount)
	require.Nil(t, out.Master)
}

// ---------------------------------------------------------------------------
// PublishMaster CountCards error (deck exists, count fails)
// ---------------------------------------------------------------------------

func TestMasterCatalog_PublishMaster_CountCardsError(t *testing.T) {
	t.Parallel()
	mcg := masterCardgroup("id-1")
	sentinel := eris.New("count boom")
	repo := &mockMasterCatalogRepository{
		findByIDForUpdateTxFn: func(_ repository.Tx, _ string) (*domain.MasterCardgroup, error) { return mcg, nil },
		countCardsTxFn:        func(_ repository.Tx, _ string) (int64, error) { return 0, sentinel },
	}
	uc := NewMasterCatalogUsecase(nil, repo, &mockCopyMasterToUserUC{}, newTestAdminGate(true))
	out, err := uc.PublishMaster(authedCtx("admin1"), mcg.ID)
	require.ErrorIs(t, err, sentinel)
	require.EqualError(t, err, "usecase: master catalog: publish master: count cards: count boom")
	require.Zero(t, out)
}
