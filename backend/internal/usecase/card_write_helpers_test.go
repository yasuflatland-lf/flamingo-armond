package usecase

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"

	"github.com/google/uuid"
	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"
)

func TestParseIDs(t *testing.T) {
	t.Parallel()

	const valid1 = cardCursorID
	valid2 := uuid.NewString()

	got := parseIDs[domain.CardID]([]string{"not-a-uuid", strings.ToUpper(valid1), "urn:uuid:" + valid1, "", valid2})
	require.Equal(t, []domain.CardID{valid1, domain.CardID(valid2)}, got,
		"valid ids must survive in their original order")

	require.Empty(t, parseIDs[domain.CardID](nil), "nil input yields an empty slice")
	require.Empty(t, parseIDs[domain.CardID]([]string{}), "empty input yields an empty slice")
	require.Empty(t, parseIDs[domain.CardID]([]string{"junk", "more-junk"}),
		"all-malformed input yields an empty slice")
}

func TestBulkDeleteCards(t *testing.T) {
	t.Parallel()

	valid := []string{cursorIDA, cursorIDB}
	want := []domain.CardID{cursorIDA, cursorIDB}
	cause := eris.New("delete failed")
	for _, tc := range []struct {
		name          string
		ids           []string
		wantValid     []domain.CardID
		deleted       int64
		delErr        error
		wantDeleted   int64
		wantCapError  bool
		wantDelCalls  int
		wantPartial   int
		wantRequested int
	}{
		{name: "over cap", ids: make([]string, maxBulkDelete+1), wantCapError: true},
		{name: "empty", ids: []string{}},
		{name: "nil"},
		{name: "all malformed", ids: []string{"junk", ""}},
		{
			name:          "partial match",
			ids:           []string{valid[0], "junk", valid[1]},
			wantValid:     want,
			deleted:       2,
			wantDeleted:   2,
			wantDelCalls:  1,
			wantPartial:   1,
			wantRequested: 3,
		},
		{
			name:         "full match",
			ids:          valid,
			wantValid:    want,
			deleted:      2,
			wantDeleted:  2,
			wantDelCalls: 1,
		},
		{
			name:         "delete error",
			ids:          valid,
			wantValid:    want,
			delErr:       cause,
			wantDelCalls: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var delCalls, partialCalls int
			deleted, err := bulkDeleteCards(tc.ids, func(ids []domain.CardID) (int64, error) {
				delCalls++
				require.Equal(t, tc.wantValid, ids)
				return tc.deleted, tc.delErr
			}, func(requested int, deleted int64) {
				partialCalls++
				require.Equal(t, tc.wantRequested, requested)
				require.Equal(t, tc.wantDeleted, deleted)
			})
			if tc.wantCapError {
				var validationErr *ucerr.ValidationError
				require.ErrorAs(t, err, &validationErr)
				require.Equal(t, "ids", validationErr.Field)
			} else if tc.delErr != nil {
				require.Same(t, tc.delErr, err)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tc.wantDeleted, deleted)
			require.Equal(t, tc.wantDelCalls, delCalls)
			require.Equal(t, tc.wantPartial, partialCalls)
		})
	}
}

func TestStageCardFacePatch(t *testing.T) {
	t.Parallel()
	front, back := " new front ", " new back "
	blank, tooLong := "  ", strings.Repeat("x", domain.CardTextMax+1)
	for _, tc := range []struct {
		name                string
		front, back         *string
		wantFront, wantBack *domain.CardText
		field, messagePart  string
	}{
		{name: "both omitted"},
		{name: "front only", front: &front, wantFront: new(domain.CardText("new front"))},
		{name: "back only", back: &back, wantBack: new(domain.CardText("new back"))},
		{name: "both", front: &front, back: &back, wantFront: new(domain.CardText("new front")), wantBack: new(domain.CardText("new back"))},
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
					wantFront = tc.wantFront.String()
				}
				if tc.wantBack != nil {
					wantBack = tc.wantBack.String()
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
