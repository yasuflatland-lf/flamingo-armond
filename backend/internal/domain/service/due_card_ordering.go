package service

import (
	"fmt"

	"backend/internal/domain"
)

type OrderingPolicy struct{}

func NewOrderingPolicy() *OrderingPolicy { return &OrderingPolicy{} }

func (p *OrderingPolicy) Compose(c domain.LearnQueueCandidates, ratio domain.NewCardRatio, limit int) []domain.DueCard {
	for _, cards := range [][]domain.DueCard{c.StrongestReviews, c.WeakestReviews, c.NewCards} {
		for _, d := range cards {
			if d.Card == nil {
				panic("domain/service: OrderingPolicy.Compose: DueCard.Card must not be nil")
			}
		}
	}
	n, r := ratio.Numerator(), ratio.ReviewShare()
	newSlots, reviewSlots := slotCounts(len(c.NewCards), len(c.StrongestReviews), limit, n, r)
	return interleave(c.NewCards[:newSlots], c.ReviewsForSlots(reviewSlots), n, r)
}

func slotCounts(newCount, reviewCount, limit, nRatio, rRatio int) (newSlots, reviewSlots int) {
	total := max(0, min(limit, newCount+reviewCount))
	target := targetNewCount(total, nRatio, nRatio+rRatio)
	newSlots = min(newCount, max(target, total-reviewCount))
	return newSlots, total - newSlots
}

func interleave(newC, reviewC []domain.DueCard, nRatio, rRatio int) []domain.DueCard {
	if nRatio <= 0 || rRatio <= 0 {
		panic(fmt.Sprintf("domain/service: interleave requires positive ratios, got nRatio=%d rRatio=%d", nRatio, rRatio))
	}
	den := nRatio + rRatio
	out := make([]domain.DueCard, 0, len(newC)+len(reviewC))
	i, j := 0, 0
	for i < len(newC) && j < len(reviewC) {
		if targetNewCount(len(out)+1, nRatio, den) > i {
			out = append(out, newC[i])
			i++
		} else {
			out = append(out, reviewC[j])
			j++
		}
	}
	out = append(out, reviewC[j:]...)
	return append(out, newC[i:]...)
}

// Floating-point rounding would break ties based on representation error.
func targetNewCount(slot, nRatio, den int) int {
	nearest := (2*slot*nRatio + den) / (2 * den)
	capped := slot * domain.NewCardRatioMaxNewShareNum / domain.NewCardRatioMaxNewShareDen
	return min(nearest, capped)
}
