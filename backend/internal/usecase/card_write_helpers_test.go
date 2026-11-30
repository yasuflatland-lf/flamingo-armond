package usecase

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"backend/internal/domain"
	"backend/internal/repository"

	"github.com/google/uuid"
	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"
)

// TestFilterParseableIDs pins the direct contract of the shared bulk-delete
// pre-filter: malformed (non-UUID) ids are dropped, valid ids survive in their
// original order, and empty input yields an empty slice.
func TestFilterParseableIDs(t *testing.T) {
	t.Parallel()

	valid1 := uuid.NewString()
	valid2 := uuid.NewString()

	got := filterParseableIDs([]string{"not-a-uuid", valid1, "", valid2})
	require.Equal(t, []string{valid1, valid2}, got,
		"valid ids must survive in their original order")

	require.Empty(t, filterParseableIDs(nil), "nil input yields an empty slice")
	require.Empty(t, filterParseableIDs([]string{}), "empty input yields an empty slice")
	require.Empty(t, filterParseableIDs([]string{"junk", "more-junk"}),
		"all-malformed input yields an empty slice")
}

func TestStageCardFacePatch(t *testing.T) {
	t.Parallel()
	front, back := " new front ", " new back "
	blank, tooLong := "  ", strings.Repeat("x", domain.CardTextMax+1)
	for _, tc := range []struct {
		name                string
		front, back         *string
		wantFront, wantBack *string
		field, messagePart  string
	}{
		{name: "both omitted"},
		{name: "front only", front: &front, wantFront: new("new front")},
		{name: "back only", back: &back, wantBack: new("new back")},
		{name: "both", front: &front, back: &back, wantFront: new("new front"), wantBack: new("new back")},
		{name: "both invalid", front: &blank, back: &tooLong, field: "front"},
		{name: "front too long skips valid back", front: &tooLong, back: &back, field: "front", messagePart: strconv.Itoa(domain.CardTextMax)},
		{name: "back required", back: &blank, field: "back"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			check := func(t *testing.T, target cardFaceMutator, frontText, backText *domain.CardText) {
				t.Helper()
				f, b, info, err := stageCardFacePatch(target, tc.front, tc.back, "usecase: test")
				require.NoError(t, err)
				require.Equal(t, tc.wantFront, f)
				require.Equal(t, tc.wantBack, b)
				if tc.field == "" {
					require.Nil(t, info)
				} else {
					require.NotNil(t, info)
					require.Equal(t, tc.field, info.Field)
					require.Contains(t, info.Message, tc.messagePart)
				}
				wantFront, wantBack := "old front", "old back"
				if tc.wantFront != nil {
					wantFront = *tc.wantFront
				}
				if tc.wantBack != nil {
					wantBack = *tc.wantBack
				}
				require.Equal(t, wantFront, frontText.String())
				require.Equal(t, wantBack, backText.String())
			}
			t.Run("card", func(t *testing.T) {
				c := &domain.Card{CardFace: domain.CardFace{Front: "old front", Back: "old back"}}
				check(t, c, &c.Front, &c.Back)
			})
			t.Run("master card", func(t *testing.T) {
				c := &domain.MasterCard{CardFace: domain.CardFace{Front: "old front", Back: "old back"}}
				check(t, c, &c.Front, &c.Back)
			})
		})
	}
}

type failingCardFaceMutator struct{ frontErr, backErr error }

func (m failingCardFaceMutator) UpdateFront(domain.CardText) error { return m.frontErr }
func (m failingCardFaceMutator) UpdateBack(domain.CardText) error  { return m.backErr }

func TestStageCardFacePatch_ApplyErrorIsInternal(t *testing.T) {
	t.Parallel()
	const prefix = "usecase: test card"
	cause := eris.New("mutation failed")
	for _, tc := range []struct {
		field  string
		target failingCardFaceMutator
	}{
		{"front", failingCardFaceMutator{frontErr: cause}},
		{"back", failingCardFaceMutator{backErr: cause}},
	} {
		t.Run(tc.field, func(t *testing.T) {
			t.Parallel()
			_, _, info, err := stageCardFacePatch(tc.target, new("front"), new("back"), prefix)
			require.Nil(t, info)
			assertInternalChain(t, err, prefix+": update "+tc.field)
			require.ErrorIs(t, err, cause)
		})
	}
}

func TestMapCardFaceUpdateErr(t *testing.T) {
	t.Parallel()
	const wrap = "usecase: test card: update: repo update"
	duplicate := eris.Wrap(repository.ErrCardDuplicateFront, "repository: update")
	assertValidationError(t, mapCardFaceUpdateErr(duplicate, wrap), "front", "A card with this front already exists in this cardgroup")
	violation := &repository.TextLengthViolationError{Field: "back"}
	require.Equal(t, translateTextLengthViolation(violation), mapCardFaceUpdateErr(violation, wrap))
	assertInternalChain(t, mapCardFaceUpdateErr(eris.New("database unavailable"), wrap), wrap)
	require.True(t, mapCardFaceUpdateErr(context.Canceled, wrap) == context.Canceled)
}
