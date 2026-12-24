package domain

type LearnQueueCandidates struct {
	StrongestReviews []DueCard // due reviews, highest retrievability first
	WeakestReviews   []DueCard // due reviews, lowest retrievability first
	NewCards         []DueCard
}

const ForgottenReviewSlotDivisor = 5

func ForgottenReviewSlots(reviewSlots int) int {
	if reviewSlots <= 0 {
		return 0
	}
	return max(1, reviewSlots/ForgottenReviewSlotDivisor)
}

func (c LearnQueueCandidates) ReviewsForSlots(reviewSlots int) []DueCard {
	count := min(ForgottenReviewSlots(reviewSlots), len(c.WeakestReviews))
	weakest := c.WeakestReviews[:count]
	selected := make(map[string]bool, count)
	for _, d := range weakest {
		selected[d.Card.ID] = true
	}

	reviews := make([]DueCard, 0, max(0, min(reviewSlots, len(c.StrongestReviews)+count)))
	strongest := c.StrongestReviews
	for slot := range reviewSlots {
		if slot%ForgottenReviewSlotDivisor == 0 && len(weakest) > 0 {
			reviews = append(reviews, weakest[0])
			weakest = weakest[1:]
			continue
		}
		for len(strongest) > 0 && selected[strongest[0].Card.ID] {
			strongest = strongest[1:]
		}
		if len(strongest) == 0 {
			break
		}
		reviews = append(reviews, strongest[0])
		strongest = strongest[1:]
	}
	return reviews
}
