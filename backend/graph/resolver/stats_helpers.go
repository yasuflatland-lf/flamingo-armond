package resolver

import (
	"context"

	"backend/graph/model"
	"backend/internal/domain"
	"backend/internal/usecase"
)

func toLearningStatsModel(ctx context.Context, res *usecase.LearningStatsResult) (*model.LearningStats, error) {
	loaders, gqlErr := loadersOrInternal(ctx)
	if gqlErr != nil {
		return nil, gqlErr
	}
	// Deferring thunk calls lets each loader batch its keys and both batches run concurrently.
	thunks := make([]func() (*domain.Cardgroup, error), len(res.Decks))
	for i, d := range res.Decks {
		thunks[i] = loaders.Cardgroup.Load(ctx, string(d.CardgroupID))
	}
	cardThunks := make([]func() (*domain.Card, error), len(res.StrugglingCards))
	for i, sc := range res.StrugglingCards {
		cardThunks[i] = loaders.Card.Load(ctx, string(sc.CardID))
	}

	// Deck load errors take precedence over card load errors.
	decks := make([]*model.DeckMastery, 0, len(res.Decks))
	for i, d := range res.Decks {
		cg, err := thunks[i]()
		if err != nil {
			return nil, classifyLoaderErr(ctx, err, "resolver: stats: cardgroup")
		}
		decks = append(decks, &model.DeckMastery{
			Cardgroup:    toCardgroupModel(cg),
			TotalCards:   d.TotalCards,
			LearnedCards: d.LearnedCards,
			MatureCards:  d.MatureCards,
		})
	}

	struggling := make([]*model.StrugglingCard, 0, len(res.StrugglingCards))
	for i, sc := range res.StrugglingCards {
		card, err := cardThunks[i]()
		if err != nil {
			return nil, classifyLoaderErr(ctx, err, "resolver: stats: struggling card")
		}
		struggling = append(struggling, &model.StrugglingCard{
			Card:   toCardModel(card),
			Lapses: sc.Lapses,
		})
	}

	performance365 := toPerformanceMetricsModel(res.Windows.Days365)

	return &model.LearningStats{
		Mastery: &model.MasteryBreakdown{
			InProgress:   res.Mastery.InProgress,
			Learned:      res.Mastery.Learned,
			Mature:       res.Mastery.Mature,
			TotalStudied: res.Mastery.TotalStudied,
		},
		Decks:       decks,
		OwnsAnyDeck: res.OwnsAnyDeck,
		StudyStreak: &model.StudyStreak{
			Days:               res.StudyStreak.Days,
			ThroughPreviousDay: res.StudyStreak.ThroughPreviousDay,
		},
		PerformanceWindows: &model.PerformanceWindows{
			Days365: performance365,
			Days30:  toPerformanceMetricsModel(res.Windows.Days30),
			Days7:   toPerformanceMetricsModel(res.Windows.Days7),
		},
		StrugglingCards: struggling,
	}, nil
}
