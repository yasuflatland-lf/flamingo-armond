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
	"pgregory.net/rapid"
)

func TestIsCanonicalUUID(t *testing.T) {
	t.Parallel()

	const id = "abcdef12-3456-789a-bcde-123456789abc"
	require.True(t, isCanonicalUUID(id))
	require.True(t, isCanonicalUUID(strings.ToUpper(id)))
	require.False(t, isCanonicalUUID("urn:uuid:"+id))
	require.False(t, isCanonicalUUID("{"+id+"}"))
	require.False(t, isCanonicalUUID(strings.ReplaceAll(id, "-", "")))
	require.False(t, isCanonicalUUID(""))
	require.False(t, isCanonicalUUID("not-a-uuid"))
	require.False(t, isCanonicalUUID("z"+id[1:]))
}

func TestIsCanonicalUUID_Property_AcceptsOnlyThe36CharForm(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(rt *rapid.T) {
		raw := rapid.SliceOfN(rapid.Byte(), 16, 16).Draw(rt, "uuid")
		id := uuid.UUID(raw).String()
		require.True(rt, isCanonicalUUID(id))
		require.False(rt, isCanonicalUUID("urn:uuid:"+id))
		require.False(rt, isCanonicalUUID("{"+id+"}"))
		require.False(rt, isCanonicalUUID(strings.ReplaceAll(id, "-", "")))
	})
}

func TestFilterParseableIDs(t *testing.T) {
	t.Parallel()

	valid1 := uuid.NewString()
	valid2 := uuid.NewString()

	got := filterParseableIDs([]string{"not-a-uuid", valid1, "urn:uuid:" + valid1, "", valid2})
	require.Equal(t, []string{valid1, valid2}, got,
		"valid ids must survive in their original order")

	require.Empty(t, filterParseableIDs(nil), "nil input yields an empty slice")
	require.Empty(t, filterParseableIDs([]string{}), "empty input yields an empty slice")
	require.Empty(t, filterParseableIDs([]string{"junk", "more-junk"}),
		"all-malformed input yields an empty slice")
}

func TestBulkDeleteCards(t *testing.T) {
	t.Parallel()

	valid := []string{uuid.NewString(), uuid.NewString()}
	cause := eris.New("delete failed")
	for _, tc := range []struct {
		name          string
		ids           []string
		wantValid     []string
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
			wantValid:     valid,
			deleted:       2,
			wantDeleted:   2,
			wantDelCalls:  1,
			wantPartial:   1,
			wantRequested: 3,
		},
		{
			name:         "full match",
			ids:          valid,
			wantValid:    valid,
			deleted:      2,
			wantDeleted:  2,
			wantDelCalls: 1,
		},
		{
			name:         "delete error",
			ids:          valid,
			wantValid:    valid,
			delErr:       cause,
			wantDelCalls: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var delCalls, partialCalls int
			deleted, err := bulkDeleteCards(tc.ids, func(ids []string) (int64, error) {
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
