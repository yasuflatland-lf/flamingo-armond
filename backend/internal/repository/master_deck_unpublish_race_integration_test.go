package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/usecase"
)

// A fake cannot exercise the FOR SHARE row lock that serializes merges and unpublishes.
// If the merge locks first, unpublishing must wait until the merge commits.
func TestMergeMaster_Integration_UnpublishCommitsBeforeTxBody_NoCardsImported(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	ownerID := insertAuthUser(t, ctx)
	authedCtx := auth.ContextWithUser(ctx, &auth.AuthUser{
		Sub: ownerID,
	})

	masterID := seedMasterDeck(t, ctx, "Unpublish Race "+uuid.NewString(), []*domain.MasterCard{
		{ID: domain.MasterCardID(uuid.NewString()), CardFace: domain.CardFace{Front: domain.CardText("alpha"), Back: domain.CardText("alpha-back")}, Position: 0},
		{ID: domain.MasterCardID(uuid.NewString()), CardFace: domain.CardFace{Front: domain.CardText("beta"), Back: domain.CardText("beta-back")}, Position: 1},
	})
	destID := seedOwnedCardgroupWithCards(t, ctx, ownerID, "Race Dest "+uuid.NewString(), nil)

	// The uncommitted update blocks FOR SHARE while the catalog still sees a published deck.
	unpublishTx, err := sqlDBHandle(t).BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = unpublishTx.Rollback() }()
	_, err = unpublishTx.ExecContext(ctx,
		`UPDATE master_cardgroups SET status = 'draft' WHERE id = $1`, masterID)
	require.NoError(t, err)

	uc := newMasterCatalogImportUsecaseForParityTest(t)

	type mergeResult struct {
		out usecase.MergeMasterOutcome
		err error
	}
	done := make(chan mergeResult, 1)
	go func() {
		out, mergeErr := uc.MergeMaster(authedCtx, usecase.MergeMasterInput{MasterCardgroupID: masterID, CardgroupID: string(destID)})
		done <- mergeResult{out: out, err: mergeErr}
	}()

	select {
	case r := <-done:
		t.Fatalf("merge completed while an uncommitted unpublish held the master row: out=%+v err=%v", r.out, r.err)
	case <-time.After(500 * time.Millisecond):
		// On a slow machine the probe may start after commit and still see the draft.
	}

	require.NoError(t, unpublishTx.Commit())

	select {
	case r := <-done:
		require.NoError(t, r.err)
		assert.True(t, r.out.NotFound,
			"an unpublish committed before the merge writes must yield the not-found outcome")
		assert.Nil(t, r.out.Cardgroup)
		assert.Zero(t, r.out.Added)
		assert.Zero(t, r.out.Updated)
	case <-time.After(30 * time.Second):
		t.Fatal("merge did not finish after the unpublish committed")
	}

	got := listCardsByCardgroup(t, ctx, string(destID))
	assert.Empty(t, got, "no master cards may be imported into the destination")
}
