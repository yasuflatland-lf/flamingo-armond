package repository_test

import (
	"context"
	"math"
	"math/rand/v2"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
)

func seedStatsCard(t *testing.T, user string, deck domain.CardgroupID, phase domain.FSRSPhase, stability float64, lapses int) string {
	t.Helper()
	ctx := context.Background()
	card := newCard(deck, "stats front "+uuid.NewString(), "back")
	require.NoError(t, repository.NewCardRepository(testDB.GORM).Create(ctx, card))
	row := domain.NewUserCardFSRSForNewCard(domain.UserID(user), card.ID, time.Now().UTC())
	row.State.Phase = phase
	row.State.Stability = stability
	row.State.Lapses = lapses
	require.NoError(t, upsertUserCardFSRSTx(ctx, testDB.GORM, row))
	return string(card.ID)
}

func TestTallyMasteryByUser_Property_MatchesReferenceModel(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	user := insertAuthUser(t, ctx)
	decks := make([]domain.CardgroupID, 4)
	for i := range decks {
		decks[i] = insertCardgroup(t, ctx, user).ID
	}
	rng := rand.New(rand.NewPCG(42, 17))
	values := []float64{math.Nextafter(7, 0), 7, math.Nextafter(21, 0), 21, domain.MinStability, domain.MaxStability}
	for range 100 {
		values = append(values, domain.MinStability+rng.Float64()*40)
	}

	counts := map[domain.CardgroupID]map[domain.MasteryTier]int{}
	for _, stability := range values {
		deck := decks[rng.IntN(len(decks))]
		seedStatsCard(t, user, deck, domain.FSRSPhase(rng.IntN(4)), stability, 0)
		tier := domain.TierInProgress
		if stability >= 21 {
			tier = domain.TierMature
		} else if stability >= 7 {
			tier = domain.TierLearned
		}
		if counts[deck] == nil {
			counts[deck] = map[domain.MasteryTier]int{}
		}
		counts[deck][tier]++
	}
	var want []domain.MasteryTally
	for deck, tiers := range counts {
		for tier, count := range tiers {
			want = append(want, domain.MasteryTally{CardgroupID: deck, Tier: tier, Count: count})
		}
	}
	got, err := repository.NewUserCardFSRSRepository(testDB.GORM).TallyMasteryByUser(ctx, domain.UserID(user))
	require.NoError(t, err)
	require.ElementsMatch(t, want, got)
}

func TestTallyMasteryByUser_InvalidRowErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := repository.NewUserCardFSRSRepository(testDB.GORM)
	for _, tc := range []struct {
		name      string
		phase     domain.FSRSPhase
		stability float64
	}{
		{"below new", domain.FSRSPhaseNew - 1, 7},
		{"above relearning", domain.FSRSPhaseRelearning + 1, 7},
		{"zero", domain.FSRSPhaseReview, 0},
		{"below minimum", domain.FSRSPhaseReview, domain.MinStability / 2},
		{"above maximum", domain.FSRSPhaseReview, domain.MaxStability + 1},
		{"nan", domain.FSRSPhaseReview, math.NaN()},
		{"positive infinity", domain.FSRSPhaseReview, math.Inf(1)},
		{"negative infinity", domain.FSRSPhaseReview, math.Inf(-1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := insertAuthUser(t, ctx)
			deck := insertCardgroup(t, ctx, user).ID
			id := seedStatsCard(t, user, deck, tc.phase, tc.stability, 1)
			_, err := repo.TallyMasteryByUser(ctx, domain.UserID(user))
			require.ErrorContains(t, err, id)
		})
	}
}

func TestListStrugglingCards_Property_MatchesReferenceModel(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	user := insertAuthUser(t, ctx)
	deck := insertCardgroup(t, ctx, user).ID
	rng := rand.New(rand.NewPCG(19, 31))
	type candidate struct {
		domain.StrugglingCard
		stability float64
	}
	var ranked []candidate
	seed := func(lapses int, stability float64) {
		id := seedStatsCard(t, user, deck, domain.FSRSPhaseReview, stability, lapses)
		state := domain.FSRSState{Lapses: lapses, Stability: stability}
		if state.IsStruggling() {
			ranked = append(ranked, candidate{domain.StrugglingCard{CardID: domain.CardID(id), Lapses: lapses}, stability})
		}
	}
	for range 3 {
		seed(5, domain.LearnedStabilityDays)
	}
	seed(1, math.Nextafter(domain.LearnedStabilityDays, 0))
	seed(1, domain.LearnedStabilityDays)
	seed(1, domain.MatureStabilityDays)
	for range 94 {
		seed(rng.IntN(5), float64(1+rng.IntN(6)))
	}
	sort.Slice(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.Lapses != b.Lapses {
			return a.Lapses > b.Lapses
		}
		if a.stability != b.stability {
			return a.stability < b.stability
		}
		return a.CardID < b.CardID
	})
	want := make([]domain.StrugglingCard, len(ranked))
	for i, c := range ranked {
		want[i] = c.StrugglingCard
	}
	repo := repository.NewUserCardFSRSRepository(testDB.GORM)
	for _, limit := range []int{0, 1, 2, 10, 100} {
		got, err := repo.ListStrugglingCards(ctx, domain.UserID(user), limit)
		require.NoError(t, err)
		require.Equal(t, want[:min(limit, len(want))], got, "limit %d", limit)
	}
}

func TestListStrugglingCards_LeavesOutLearnedCards(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	user := insertAuthUser(t, ctx)
	deck := insertCardgroup(t, ctx, user).ID
	seedStatsCard(t, user, deck, domain.FSRSPhaseReview, 30, 8)
	id := seedStatsCard(t, user, deck, domain.FSRSPhaseReview, 2, 3)
	repo := repository.NewUserCardFSRSRepository(testDB.GORM)
	cards, err := repo.ListStrugglingCards(ctx, domain.UserID(user), 10)
	require.NoError(t, err)
	require.Equal(t, []domain.StrugglingCard{{CardID: domain.CardID(id), Lapses: 3}}, cards)
}

func TestListStrugglingCards_LearnedCardsDoNotUseTheLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	user := insertAuthUser(t, ctx)
	deck := insertCardgroup(t, ctx, user).ID
	for range 10 {
		seedStatsCard(t, user, deck, domain.FSRSPhaseReview, 30, 9)
	}
	id := seedStatsCard(t, user, deck, domain.FSRSPhaseReview, 2, 1)
	repo := repository.NewUserCardFSRSRepository(testDB.GORM)
	cards, err := repo.ListStrugglingCards(ctx, domain.UserID(user), 10)
	require.NoError(t, err)
	require.Equal(t, []domain.StrugglingCard{{CardID: domain.CardID(id), Lapses: 1}}, cards)
}

func TestStatsQueries_ScopeByViewer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	viewer, owner := insertAuthUser(t, ctx), insertAuthUser(t, ctx)
	deck := insertCardgroup(t, ctx, owner).ID
	id := seedStatsCard(t, viewer, deck, domain.FSRSPhaseReview, 6, 2)
	seedStatsCard(t, owner, deck, domain.FSRSPhaseReview, 21, 5)
	repo := repository.NewUserCardFSRSRepository(testDB.GORM)
	tallies, err := repo.TallyMasteryByUser(ctx, domain.UserID(viewer))
	require.NoError(t, err)
	require.Equal(t, []domain.MasteryTally{{CardgroupID: deck, Tier: domain.TierInProgress, Count: 1}}, tallies)
	cards, err := repo.ListStrugglingCards(ctx, domain.UserID(viewer), 10)
	require.NoError(t, err)
	require.Equal(t, []domain.StrugglingCard{{CardID: domain.CardID(id), Lapses: 2}}, cards)
}
