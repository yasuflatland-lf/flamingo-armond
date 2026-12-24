package service

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
)

func TestInterleave_Property_FollowsRatioRules(t *testing.T) {
	t.Parallel()

	var ratios []domain.NewCardRatio
	for den := 2; den <= domain.NewCardRatioDenMax; den++ {
		for num := 1; num < den; num++ {
			ratio, err := domain.ParseNewCardRatio(num, den)
			if err == nil && ratio.Denominator() == den {
				ratios = append(ratios, ratio)
			}
		}
	}

	rapid.Check(t, func(t *rapid.T) {
		// Independent counts exercise appending the remaining cards when one kind runs out.
		newCount := rapid.IntRange(0, 60).Draw(t, "newCount")
		reviewCount := rapid.IntRange(0, 60).Draw(t, "reviewCount")
		cards := make([]domain.DueCard, 0, newCount+reviewCount)
		for i := 0; i < newCount; i++ {
			card := dueCard(fmt.Sprintf("new-%d", i), domain.FSRSPhaseNew, time.Time{})
			if rapid.Bool().Draw(t, "unscheduled") {
				card.Schedule = nil
			}
			cards = append(cards, card)
		}
		for i := 0; i < reviewCount; i++ {
			phase := rapid.SampledFrom([]domain.FSRSPhase{
				domain.FSRSPhaseLearning, domain.FSRSPhaseReview, domain.FSRSPhaseRelearning,
			}).Draw(t, "reviewPhase")
			cards = append(cards, dueCard(fmt.Sprintf("review-%d", i), phase, time.Time{}))
		}
		in := rapid.Permutation(cards).Draw(t, "inputOrder")
		var wantNew, wantReview []domain.DueCard
		for _, card := range in {
			if strings.HasPrefix(string(card.Card.ID), "new-") {
				wantNew = append(wantNew, card)
			} else {
				wantReview = append(wantReview, card)
			}
		}

		for _, ratio := range ratios {
			got := interleave(wantNew, wantReview, ratio.Numerator(), ratio.ReviewShare())
			checkInterleaveRatioRules(t, got, wantNew, wantReview, ratio)
		}
	})
}

func checkInterleaveRatioRules(t *rapid.T, got, wantNew, wantReview []domain.DueCard, ratio domain.NewCardRatio) {
	num, den := ratio.Numerator(), ratio.Denominator()

	require.Len(t, got, len(wantNew)+len(wantReview))
	var gotNew, gotReview []domain.DueCard
	for _, card := range got {
		if strings.HasPrefix(string(card.Card.ID), "new-") {
			gotNew = append(gotNew, card)
		} else {
			gotReview = append(gotReview, card)
		}
	}
	if !slices.Equal(wantNew, gotNew) {
		t.Fatalf("ratio %d/%d: new subsequence got %v, want %v", num, den, cardIDs(gotNew), cardIDs(wantNew))
	}
	if !slices.Equal(wantReview, gotReview) {
		t.Fatalf("ratio %d/%d: review subsequence got %v, want %v", num, den, cardIDs(gotReview), cardIDs(wantReview))
	}

	share := big.NewRat(int64(num), int64(den))
	maxShare := big.NewRat(4, 5)
	newSeen, reviewSeen := 0, 0
	for i, card := range got {
		if newSeen == len(wantNew) {
			require.True(t, slices.Equal(wantReview[reviewSeen:], got[i:]), "ratio %d/%d: trailing reviews", num, den)
			break
		}
		if reviewSeen == len(wantReview) {
			require.True(t, slices.Equal(wantNew[newSeen:], got[i:]), "ratio %d/%d: trailing new cards", num, den)
			break
		}
		if strings.HasPrefix(string(card.Card.ID), "new-") {
			newSeen++
		} else {
			reviewSeen++
		}

		k := i + 1
		actualShare := big.NewRat(int64(newSeen), int64(k))
		require.LessOrEqual(t, actualShare.Cmp(maxShare), 0, "ratio %d/%d: prefix %d exceeds 80%% new", num, den, k)

		// FloatString rounds exact rational values to the nearest integer with positive half ties rounded up.
		prefixSize := big.NewRat(int64(k), 1)
		ideal := new(big.Rat).Mul(prefixSize, share)
		nearest, err := strconv.Atoi(ideal.FloatString(0))
		require.NoError(t, err)
		capCount := new(big.Rat).Mul(prefixSize, maxShare)
		capped := int(new(big.Int).Quo(capCount.Num(), capCount.Denom()).Int64())
		require.Equal(t, min(nearest, capped), newSeen, "ratio %d/%d: prefix %d new count", num, den, k)
	}

	const sessionSize = 20
	if len(wantNew) >= sessionSize && len(wantReview) >= sessionSize {
		newInSession := 0
		for _, card := range got[:sessionSize] {
			if strings.HasPrefix(string(card.Card.ID), "new-") {
				newInSession++
			}
		}
		require.Equal(t, sessionSize*num/den, newInSession, "ratio %d/%d: first 20 cards", num, den)
	}
}
