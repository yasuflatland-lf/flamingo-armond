package domain

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestNewCardFace(t *testing.T) {
	t.Parallel()

	maxText := strings.Repeat("e\u0301", CardTextMax)
	overLimit := maxText + "e\u0301"
	cases := []struct {
		name        string
		front, back string
		want        CardFace
		wantErr     error
	}{
		{name: "trims both sides", front: "  front\n", back: "\tback  ", want: CardFace{Front: "front", Back: "back"}},
		{name: "accepts the grapheme limit on both sides", front: maxText, back: maxText, want: CardFace{Front: CardText(maxText), Back: CardText(maxText)}},
		{name: "front required takes precedence", front: " ", back: overLimit, wantErr: ErrCardFrontRequired},
		{name: "front length takes precedence", front: overLimit, back: " ", wantErr: ErrCardFrontTooLong},
		{name: "back required", front: "front", back: " ", wantErr: ErrCardBackRequired},
		{name: "back too long", front: "front", back: overLimit, wantErr: ErrCardBackTooLong},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			face, err := NewCardFace(tc.front, tc.back)
			require.ErrorIs(t, err, tc.wantErr)
			require.Equal(t, tc.want, face)
		})
	}
}

func TestCardFaceFromValidated_RejectsZeroValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		front, back CardText
		wantErr     error
	}{
		{name: "zero front", back: "back", wantErr: ErrCardFrontRequired},
		{name: "zero back", front: "front", wantErr: ErrCardBackRequired},
		{name: "both zero", wantErr: ErrCardFrontRequired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			face, err := CardFaceFromValidated(tc.front, tc.back)
			require.ErrorIs(t, err, tc.wantErr)
			require.Zero(t, face)
		})
	}

	t.Run("keeps validated values verbatim", func(t *testing.T) {
		t.Parallel()

		want := CardFace{Front: "  front  ", Back: "  back  "}
		face, err := CardFaceFromValidated(want.Front, want.Back)
		require.NoError(t, err)
		require.Equal(t, want, face)
	})
}

func TestCardFace_UpdateFront_UpdateBack(t *testing.T) {
	t.Parallel()

	face := CardFace{Front: "front", Back: "back"}
	require.NoError(t, face.UpdateFront("  new front  "))
	require.Equal(t, CardFace{Front: "  new front  ", Back: "back"}, face)
	require.NoError(t, face.UpdateBack("  new back  "))
	want := CardFace{Front: "  new front  ", Back: "  new back  "}
	require.Equal(t, want, face)

	require.ErrorIs(t, face.UpdateFront(""), ErrCardFrontRequired)
	require.Equal(t, want, face)
	require.ErrorIs(t, face.UpdateBack(""), ErrCardBackRequired)
	require.Equal(t, want, face)
}

func TestNewCardFace_Property_MatchesParseCardText(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		front := genText(8, CardTextMax).Draw(t, "front")
		back := genText(8, CardTextMax).Draw(t, "back")
		wantFront, wantBack, wantErr := cardSideOracle(front, back)

		face, err := NewCardFace(front, back)
		require.ErrorIs(t, err, wantErr)
		require.Equal(t, CardFace{Front: wantFront, Back: wantBack}, face)
	})
}
