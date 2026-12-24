package usecase

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

func TestCardImport_Import_BatchSharesCreatedAtAndIDsAscend(t *testing.T) {
	t.Parallel()
	const n = 500
	var payload strings.Builder
	for i := range n {
		payload.WriteString(stringFront("front", i) + "\tback\n")
	}
	repo := &mockDictCardRepo{inserted: n}
	tx, _ := dictTxRunner()
	uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)
	_, err := uc.Import(authedCtx("user-1"), ImportCardsInput{CardgroupID: testCardgroupID, Payload: ImportText{Text: payload.String()}})
	require.NoError(t, err)
	require.Len(t, repo.captured, n)
	require.False(t, repo.captured[0].CreatedAt.IsZero())
	for i, c := range repo.captured {
		require.Equal(t, stringFront("front", i), string(c.Front))
		require.Equal(t, repo.captured[0].CreatedAt, c.CreatedAt)
		require.Zero(t, c.Position)
		if i > 0 {
			require.Less(t, repo.captured[i-1].ID, c.ID)
		}
	}
}

func TestMasterDeck_Merge_BatchSharesCreatedAtAndKeepsOfficialPosition(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"
	masterCards := []*domain.MasterCard{
		masterCard("mc-1", masterID, "alpha", "first", 4),
		masterCard("mc-2", masterID, "beta", "second", 11),
		masterCard("mc-3", masterID, "gamma", "third", 30),
	}
	user := &fakeUserCardRepo{}
	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: masterCards}},
		user,
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: mustCardgroup(t, destID, ownerID, "My Deck")}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(t.Context(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.NoError(t, err)
	require.Len(t, user.captured, 1)
	batch := user.captured[0]
	require.Len(t, batch, len(masterCards))
	require.False(t, batch[0].CreatedAt.IsZero())
	for i, c := range batch {
		require.Equal(t, batch[0].CreatedAt, c.CreatedAt)
		require.Equal(t, masterCards[i].Front, c.Front)
		require.Equal(t, masterCards[i].Position, c.Position)
	}
}
