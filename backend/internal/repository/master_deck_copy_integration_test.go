package repository_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase"
)

func seedMasterDeck(t *testing.T, ctx context.Context, name string, cards []*domain.MasterCard) string {
	t.Helper()
	mcgRepo := repository.NewMasterCardgroupRepository(testDB.GORM)
	mcRepo := repository.NewMasterCardRepository(testDB.GORM)

	mcg := &domain.MasterCardgroup{
		ID:               domain.MasterCardgroupID(uuid.NewString()),
		Name:             domain.CardgroupName(name),
		Status:           domain.MasterStatusPublished,
		IsDefaultStarter: true,
	}
	createMasterCardgroupForTest(t, ctx, mcgRepo, mcg)
	for _, c := range cards {
		c.MasterCardgroupID = mcg.ID
		createMasterCardForTest(t, ctx, mcRepo, c)
	}
	return string(mcg.ID)
}

func masterCardFixture(front, back string, position int) *domain.MasterCard {
	return &domain.MasterCard{
		ID: domain.MasterCardID(uuid.NewString()),
		CardFace: domain.CardFace{
			Front: domain.CardText(front),
			Back:  domain.CardText(back),
		},
		Position: position,
	}
}

// Direct SQL keeps the assertion independent of repository filters.
func countCardgroupsForOwner(t *testing.T, ctx context.Context, ownerID string) int {
	t.Helper()
	var n int
	row := sqlDBHandle(t).QueryRowContext(ctx,
		`SELECT count(*) FROM cardgroups WHERE owner_id = $1`, ownerID)
	require.NoError(t, row.Scan(&n))
	return n
}

func countFSRSRowsForUser(t *testing.T, ctx context.Context, ownerID string) int {
	t.Helper()
	var n int
	row := sqlDBHandle(t).QueryRowContext(ctx,
		`SELECT count(*) FROM user_card_fsrs WHERE user_id = $1`, ownerID)
	require.NoError(t, row.Scan(&n))
	return n
}

func newMasterDeckUsecaseForTest(t *testing.T) usecase.CopyMasterToUserUsecase {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	return usecase.NewMasterDeckUsecase(
		repository.NewMasterCardgroupRepository(testDB.GORM),
		repository.NewMasterCardRepository(testDB.GORM),
		repository.NewCardRepository(testDB.GORM),
		repository.NewCardgroupRepository(testDB.GORM),
		repository.NewUserRoleRepository(testDB.GORM),
		repository.NewTxRunner(testDB.GORM),
		logger,
	)
}

func TestCopyMasterToUser_Integration_CopiesDeckWithNoFSRSState(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)

	name := "Integration Starter " + uuid.NewString()
	masterID := seedMasterDeck(t, ctx, name, []*domain.MasterCard{
		masterCardFixture("front-1", "back-1", 0),
		masterCardFixture("front-2", "back-2", 1),
		masterCardFixture("front-3", "back-3", 2),
	})

	uc := newMasterDeckUsecaseForTest(t)
	copyRes, err := uc.CopyMasterToUser(ctx, domain.MasterCardgroupID(masterID), domain.UserID(ownerID))
	cg := copyRes.Cardgroup
	require.NoError(t, err)
	require.NotNil(t, cg)

	require.NotEmpty(t, cg.ID)
	assert.Equal(t, ownerID, string(cg.OwnerID))
	assert.Equal(t, domain.CardgroupName(name), cg.Name)
	assert.Equal(t, 1, countCardgroupsForOwner(t, ctx, ownerID))

	cgRepo := repository.NewCardgroupRepository(testDB.GORM)
	persisted, err := cgRepo.FindByID(ctx, string(cg.ID))
	require.NoError(t, err)
	assert.Equal(t, ownerID, string(persisted.OwnerID))
	assert.Equal(t, domain.CardgroupName(name), persisted.Name)

	got := listCardsByCardgroup(t, ctx, string(cg.ID))
	require.Len(t, got, 3)

	byFront := map[domain.CardText]*cardReadbackRow{}
	for _, c := range got {
		assert.Equal(t, cg.ID, c.CardgroupID, "card reparented to the new cardgroup")
		assert.NotEmpty(t, c.ID)
		byFront[c.Front] = c
	}
	require.Contains(t, byFront, domain.CardText("front-1"))
	assert.Equal(t, domain.CardText("back-1"), byFront["front-1"].Back)
	assert.Equal(t, 0, byFront["front-1"].Position)
	assert.Equal(t, domain.CardText("back-2"), byFront["front-2"].Back)
	assert.Equal(t, 1, byFront["front-2"].Position)
	assert.Equal(t, domain.CardText("back-3"), byFront["front-3"].Back)
	assert.Equal(t, 2, byFront["front-3"].Position)

	mcRepo := repository.NewMasterCardRepository(testDB.GORM)
	masterCards, err := mcRepo.ListByMasterCardgroup(ctx, domain.MasterCardgroupID(masterID))
	require.NoError(t, err)
	masterIDs := map[string]struct{}{}
	for _, mc := range masterCards {
		masterIDs[string(mc.ID)] = struct{}{}
	}
	for _, c := range got {
		_, clash := masterIDs[c.ID]
		assert.False(t, clash, "copied card id %s must not reuse a master card id", c.ID)
	}

	assert.Equal(t, 0, countFSRSRowsForUser(t, ctx, ownerID),
		"the copy primitive writes no per-user FSRS rows")
}

func TestCopyMasterToUser_Integration_MissingMasterCreatesNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)

	uc := newMasterDeckUsecaseForTest(t)
	copyRes, err := uc.CopyMasterToUser(ctx, domain.MasterCardgroupID(uuid.NewString()), domain.UserID(ownerID))
	cg := copyRes.Cardgroup
	require.Error(t, err)
	assert.Nil(t, cg)

	assert.Equal(t, 0, countCardgroupsForOwner(t, ctx, ownerID),
		"a failed copy leaves no cardgroup behind")
}
