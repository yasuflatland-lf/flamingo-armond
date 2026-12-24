package service

import (
	"slices"
	"time"

	"github.com/rotisserie/eris"

	"backend/internal/domain"
)

type MasteryBreakdown struct{ InProgress, Learned, Mature, TotalStudied int }

// Separate non-transactional mastery and total queries allow concurrent deletion to make acquired
// exceed TotalCards, so consumers must clamp acquired to TotalCards at display time.
type DeckMastery struct {
	CardgroupID  domain.CardgroupID
	TotalCards   int
	LearnedCards int
	MatureCards  int
}

func AggregateMastery(tallies []domain.MasteryTally, deckCardTotals map[domain.CardgroupID]int) (MasteryBreakdown, []DeckMastery, error) {
	type deckAcc struct{ learned, mature int }
	perDeck := make(map[domain.CardgroupID]*deckAcc, len(deckCardTotals))
	var mastery MasteryBreakdown
	for _, s := range tallies {
		mastery.TotalStudied += s.Count
		acc := perDeck[s.CardgroupID]
		if acc == nil {
			acc = &deckAcc{}
			perDeck[s.CardgroupID] = acc
		}
		switch s.Tier {
		case domain.TierInProgress:
			mastery.InProgress += s.Count
		case domain.TierLearned:
			mastery.Learned += s.Count
			acc.learned += s.Count
		case domain.TierMature:
			mastery.Mature += s.Count
			acc.mature += s.Count
		default:
			return MasteryBreakdown{}, nil, eris.Errorf("service: aggregate mastery: unhandled MasteryTier %d", s.Tier)
		}
	}

	deckIDs := make([]domain.CardgroupID, 0, len(deckCardTotals))
	for id, total := range deckCardTotals {
		if total == 0 {
			continue
		}
		deckIDs = append(deckIDs, id)
	}
	slices.Sort(deckIDs)

	decks := make([]DeckMastery, 0, len(deckIDs))
	for _, id := range deckIDs {
		acc := perDeck[id]
		var learned, mature int
		if acc != nil {
			learned, mature = acc.learned, acc.mature
		}
		decks = append(decks, DeckMastery{
			CardgroupID:  id,
			TotalCards:   deckCardTotals[id],
			LearnedCards: learned,
			MatureCards:  mature,
		})
	}
	return mastery, decks, nil
}

type PerformanceMetrics struct {
	SuccessRate      float64
	AvgDifficulty    float64
	RetentionRate    float64
	StudyStreak      int
	ReviewCount      int
	KnownReviewCount int
}

const (
	performanceWindowDays30 = 30
	performanceWindowDays7  = 7
)

type WindowedMetrics struct {
	Days365 PerformanceMetrics
	Days30  PerformanceMetrics
	Days7   PerformanceMetrics
}

func NewReviewTallyWindow(now time.Time, days int) domain.ReviewTallyWindow {
	return domain.ReviewTallyWindow{
		Since:   now.AddDate(0, 0, -days),
		Since30: now.AddDate(0, 0, -performanceWindowDays30),
		Since7:  now.AddDate(0, 0, -performanceWindowDays7),
	}
}

func ComputeWindowedMetrics(tallies []domain.ReviewTally, now time.Time) WindowedMetrics {
	var full, month, week reviewTotals
	daysSeen := make(map[string]struct{})
	for _, t := range tallies {
		daysSeen[t.LearnDay] = struct{}{}
		full.add(t)
		if t.InLast30 {
			month.add(t)
		}
		if t.InLast7 {
			week.add(t)
		}
	}
	streak := studyStreak(daysSeen, now)
	return WindowedMetrics{Days365: full.metrics(streak), Days30: month.metrics(streak), Days7: week.metrics(streak)}
}

type reviewTotals struct {
	reviews, successes, known, retained int
	difficultySum                       float64
}

func (r *reviewTotals) add(t domain.ReviewTally) {
	r.reviews += t.Count
	r.difficultySum += t.DifficultySum
	if t.Rating.IsSuccess() {
		r.successes += t.Count
	}
	if t.Known {
		r.known += t.Count
	}
	if countsAsRetained(t) {
		r.retained += t.Count
	}
}

func countsAsRetained(t domain.ReviewTally) bool { return t.Known && t.Rating != domain.RatingAgain }

func (r reviewTotals) metrics(streak int) PerformanceMetrics {
	if r.reviews == 0 {
		return PerformanceMetrics{SuccessRate: 0.5, AvgDifficulty: 0.5, RetentionRate: 0.5, StudyStreak: streak}
	}
	return PerformanceMetrics{
		SuccessRate:      ratio(r.successes, r.reviews),
		AvgDifficulty:    r.difficultySum / float64(r.reviews),
		RetentionRate:    ratio(r.retained, r.known),
		StudyStreak:      streak,
		ReviewCount:      r.reviews,
		KnownReviewCount: r.known,
	}
}

func studyStreak(daysSeen map[string]struct{}, now time.Time) int {
	streak := 0
	for day := domain.StartOfLearnDay(now); ; day = day.AddDate(0, 0, -1) {
		if _, ok := daysSeen[domain.LearnDayKey(day)]; !ok {
			return streak
		}
		streak++
	}
}

func ratio(numerator, denominator int) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}
