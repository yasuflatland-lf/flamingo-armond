package resolver_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/graph-gophers/dataloader/v7"

	"backend/graph/generated"
	"backend/graph/resolver"
	"backend/internal/domain"
	"backend/internal/domain/service"
	"backend/internal/gqlerr"
	"backend/internal/loader"
	"backend/internal/usecase"
)

type mockStatsUsecase struct {
	result *usecase.LearningStatsResult
}

func (m *mockStatsUsecase) MyLearningStats(_ context.Context) (*usecase.LearningStatsResult, error) {
	return m.result, nil
}

func newStatsSrv(uc usecase.StatsUsecase) *handler.Server {
	r := resolver.NewResolver(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, uc)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

func ctxWithCardgroupLoader(base context.Context, cgs map[string]*domain.Cardgroup) context.Context {
	loaders := &loader.Loaders{
		Cardgroup: dataloader.NewBatchedLoader(
			func(_ context.Context, keys []string) []*dataloader.Result[*domain.Cardgroup] {
				out := make([]*dataloader.Result[*domain.Cardgroup], len(keys))
				for i, k := range keys {
					if cg, ok := cgs[k]; ok {
						out[i] = &dataloader.Result[*domain.Cardgroup]{Data: cg}
					} else {
						out[i] = &dataloader.Result[*domain.Cardgroup]{Error: loader.ErrNotFound}
					}
				}
				return out
			},
		),
	}
	return loader.WithContext(base, loaders)
}

func ctxWithCardgroupLoaderError(base context.Context, loadErr error) context.Context {
	loaders := &loader.Loaders{
		Cardgroup: dataloader.NewBatchedLoader(
			func(_ context.Context, keys []string) []*dataloader.Result[*domain.Cardgroup] {
				out := make([]*dataloader.Result[*domain.Cardgroup], len(keys))
				for i := range keys {
					out[i] = &dataloader.Result[*domain.Cardgroup]{Error: loadErr}
				}
				return out
			},
		),
	}
	return loader.WithContext(base, loaders)
}

const myLearningStatsQuery = `{"query":"{ myLearningStats { mastery { inProgress learned mature totalStudied } decks { cardgroup { id name } totalCards learnedCards matureCards } } }"}`

func TestMyLearningStats_HappyPath(t *testing.T) {
	t.Parallel()

	mock := &mockStatsUsecase{
		result: &usecase.LearningStatsResult{
			Mastery: service.MasteryBreakdown{InProgress: 4, Learned: 6, Mature: 10, TotalStudied: 20},
			Decks: []service.DeckMastery{
				{CardgroupID: "cg-1", TotalCards: 10, LearnedCards: 3, MatureCards: 7},
				{CardgroupID: "cg-2", TotalCards: 5, LearnedCards: 1, MatureCards: 2},
			},
		},
	}
	srv := newStatsSrv(mock)

	cgs := map[string]*domain.Cardgroup{
		"cg-1": {ID: domain.CardgroupID("cg-1"), OwnerID: "u-1", Name: "Deck One"},
		"cg-2": {ID: domain.CardgroupID("cg-2"), OwnerID: "u-1", Name: "Deck Two"},
	}
	ctx := ctxWithCardgroupLoader(authedCtx("u-1"), cgs)
	resp := gqlRequest(t, srv, ctx, myLearningStatsQuery)

	if errs, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	stats, _ := data["myLearningStats"].(map[string]any)
	if stats == nil {
		t.Fatalf("expected data.myLearningStats, got nil; response: %v", resp)
	}

	mastery, _ := stats["mastery"].(map[string]any)
	if mastery == nil {
		t.Fatalf("expected mastery, got nil; response: %v", resp)
	}
	if mastery["inProgress"] != float64(4) || mastery["learned"] != float64(6) ||
		mastery["mature"] != float64(10) || mastery["totalStudied"] != float64(20) {
		t.Fatalf("mastery breakdown mismatch: %v", mastery)
	}

	decks, _ := stats["decks"].([]any)
	if len(decks) != 2 {
		t.Fatalf("expected 2 decks, got %d; response: %v", len(decks), resp)
	}

	deck0, _ := decks[0].(map[string]any)
	if deck0["totalCards"] != float64(10) || deck0["learnedCards"] != float64(3) || deck0["matureCards"] != float64(7) {
		t.Fatalf("deck 0 counts mismatch (possible Learned/Mature swap): %v", deck0)
	}
	cg0, _ := deck0["cardgroup"].(map[string]any)
	if cg0 == nil {
		t.Fatalf("expected deck 0 cardgroup hydrated via DataLoader, got nil; response: %v", resp)
	}
	if cg0["id"] != "cg-1" || cg0["name"] != "Deck One" {
		t.Fatalf("expected deck 0 cardgroup {id: cg-1, name: Deck One}, got %v", cg0)
	}

	deck1, _ := decks[1].(map[string]any)
	if deck1["totalCards"] != float64(5) || deck1["learnedCards"] != float64(1) || deck1["matureCards"] != float64(2) {
		t.Fatalf("deck 1 counts mismatch (possible Learned/Mature swap): %v", deck1)
	}
	cg1, _ := deck1["cardgroup"].(map[string]any)
	if cg1 == nil {
		t.Fatalf("expected deck 1 cardgroup hydrated via DataLoader, got nil; response: %v", resp)
	}
	if cg1["id"] != "cg-2" || cg1["name"] != "Deck Two" {
		t.Fatalf("expected deck 1 cardgroup {id: cg-2, name: Deck Two}, got %v", cg1)
	}
}

func TestMyLearningStats_MissingLoaderMiddleware_ReturnsInternal(t *testing.T) {
	t.Parallel()

	mock := &mockStatsUsecase{
		result: &usecase.LearningStatsResult{
			Mastery: service.MasteryBreakdown{TotalStudied: 0},
		},
	}
	srv := newStatsSrv(mock)

	resp := gqlRequest(t, srv, authedCtx("u-1"), myLearningStatsQuery)

	code := errCode(t, resp)
	if code != string(gqlerr.CodeInternal) {
		t.Fatalf("expected INTERNAL when loaders not installed, got %q", code)
	}
}

func TestMyLearningStats_CardgroupLoadError_ContextCancelledReturnsCancelled(t *testing.T) {
	t.Parallel()

	mock := &mockStatsUsecase{
		result: &usecase.LearningStatsResult{
			Decks: []service.DeckMastery{{CardgroupID: "cg-1", TotalCards: 1}},
		},
	}
	srv := newStatsSrv(mock)

	ctx := ctxWithCardgroupLoaderError(authedCtx("u-1"), context.Canceled)
	resp := gqlRequest(t, srv, ctx, myLearningStatsQuery)

	code := errCode(t, resp)
	if code != string(gqlerr.CodeCancelled) {
		t.Fatalf("expected CANCELLED for context.Canceled loader error, got %q", code)
	}
}

func TestMyLearningStats_CardgroupLoadError_GenericReturnsInternal(t *testing.T) {
	t.Parallel()

	mock := &mockStatsUsecase{
		result: &usecase.LearningStatsResult{
			Decks: []service.DeckMastery{{CardgroupID: "cg-1", TotalCards: 1}},
		},
	}
	srv := newStatsSrv(mock)

	ctx := ctxWithCardgroupLoaderError(authedCtx("u-1"), errors.New("db down"))
	resp := gqlRequest(t, srv, ctx, myLearningStatsQuery)

	code := errCode(t, resp)
	if code != string(gqlerr.CodeInternal) {
		t.Fatalf("expected INTERNAL for a generic loader error, got %q", code)
	}
}

func ctxWithCardLoader(base context.Context, cards map[string]*domain.Card) context.Context {
	loaders := &loader.Loaders{
		Card: dataloader.NewBatchedLoader(
			func(_ context.Context, keys []string) []*dataloader.Result[*domain.Card] {
				out := make([]*dataloader.Result[*domain.Card], len(keys))
				for i, k := range keys {
					if card, ok := cards[k]; ok {
						out[i] = &dataloader.Result[*domain.Card]{Data: card}
					} else {
						out[i] = &dataloader.Result[*domain.Card]{Error: loader.ErrNotFound}
					}
				}
				return out
			},
		),
	}
	return loader.WithContext(base, loaders)
}

func ctxWithCardLoaderError(base context.Context, loadErr error) context.Context {
	loaders := &loader.Loaders{
		Card: dataloader.NewBatchedLoader(
			func(_ context.Context, keys []string) []*dataloader.Result[*domain.Card] {
				out := make([]*dataloader.Result[*domain.Card], len(keys))
				for i := range keys {
					out[i] = &dataloader.Result[*domain.Card]{Error: loadErr}
				}
				return out
			},
		),
	}
	return loader.WithContext(base, loaders)
}

const myLearningStatsDiagnosticQuery = `{"query":"{ myLearningStats { mastery { totalStudied } studyStreak { days throughPreviousDay } performanceWindows { days365 { retentionRate successRate reviewCount knownReviewCount avgDifficulty } days30 { retentionRate successRate reviewCount knownReviewCount avgDifficulty } days7 { retentionRate successRate reviewCount knownReviewCount avgDifficulty } } strugglingCards { card { id front } lapses } } }"}`

func TestMyLearningStats_LoadsDecksAndCardsTogether(t *testing.T) {
	t.Parallel()

	mock := &mockStatsUsecase{
		result: &usecase.LearningStatsResult{
			Decks:           []service.DeckMastery{{CardgroupID: "cg-1", TotalCards: 1}},
			StrugglingCards: []domain.StrugglingCard{{CardID: "card-1", Lapses: 2}},
		},
	}
	srv := newStatsSrv(mock)
	ctx, cancel := context.WithTimeout(authedCtx("u-1"), 5*time.Second)
	defer cancel()
	cardStarted := make(chan struct{})
	loaders := &loader.Loaders{
		Cardgroup: dataloader.NewBatchedLoader(
			func(ctx context.Context, keys []string) []*dataloader.Result[*domain.Cardgroup] {
				select {
				case <-cardStarted:
					return []*dataloader.Result[*domain.Cardgroup]{{Data: &domain.Cardgroup{ID: domain.CardgroupID(keys[0]), Name: "Deck One"}}}
				case <-ctx.Done():
					return []*dataloader.Result[*domain.Cardgroup]{{Error: ctx.Err()}}
				}
			},
		),
		Card: dataloader.NewBatchedLoader(
			func(_ context.Context, keys []string) []*dataloader.Result[*domain.Card] {
				close(cardStarted)
				return []*dataloader.Result[*domain.Card]{{Data: &domain.Card{ID: domain.CardID(keys[0]), CardFace: domain.CardFace{Front: "alpha"}, CardgroupID: "cg-1"}}}
			},
		),
	}
	const query = `{"query":"{ myLearningStats { decks { cardgroup { id name } } strugglingCards { card { id front } lapses } } }"}`
	resp := gqlRequest(t, srv, loader.WithContext(ctx, loaders), query)
	if ctx.Err() != nil {
		t.Fatalf("timed out waiting for both loader batches to start: %v", ctx.Err())
	}
	if errs, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	stats, _ := data["myLearningStats"].(map[string]any)
	decks, _ := stats["decks"].([]any)
	struggling, _ := stats["strugglingCards"].([]any)
	if len(decks) != 1 || len(struggling) != 1 {
		t.Fatalf("expected one deck and one struggling card, got %v", stats)
	}
	deck, _ := decks[0].(map[string]any)
	cg, _ := deck["cardgroup"].(map[string]any)
	if cg["id"] != "cg-1" || cg["name"] != "Deck One" {
		t.Fatalf("unexpected hydrated cardgroup: %v", cg)
	}
	sc, _ := struggling[0].(map[string]any)
	card, _ := sc["card"].(map[string]any)
	if card["id"] != "card-1" || card["front"] != "alpha" || sc["lapses"] != float64(2) {
		t.Fatalf("unexpected hydrated struggling card: %v", sc)
	}
}

func TestMyLearningStats_PerformanceAndStrugglingCards(t *testing.T) {
	t.Parallel()

	mock := &mockStatsUsecase{
		result: &usecase.LearningStatsResult{
			Mastery:     service.MasteryBreakdown{TotalStudied: 3},
			StudyStreak: domain.StudyStreak{Days: 5, ThroughPreviousDay: true},
			Windows: service.WindowedMetrics{
				Days365: service.PerformanceMetrics{SuccessRate: 0.81, AvgDifficulty: 0.41, RetentionRate: 0.91, ReviewCount: 365, KnownReviewCount: 300},
				Days30:  service.PerformanceMetrics{SuccessRate: 0.82, AvgDifficulty: 0.42, RetentionRate: 0.92, ReviewCount: 30, KnownReviewCount: 25},
				Days7:   service.PerformanceMetrics{SuccessRate: 0.83, AvgDifficulty: 0.43, RetentionRate: 0.93, ReviewCount: 7, KnownReviewCount: 0},
			},
			StrugglingCards: []domain.StrugglingCard{
				{CardID: "card-1", Lapses: 5},
				{CardID: "card-2", Lapses: 3},
			},
		},
	}
	srv := newStatsSrv(mock)

	cards := map[string]*domain.Card{
		"card-1": {ID: "card-1", CardFace: domain.CardFace{Front: "alpha"}, CardgroupID: domain.CardgroupID("cg-1")},
		"card-2": {ID: "card-2", CardFace: domain.CardFace{Front: "beta"}, CardgroupID: domain.CardgroupID("cg-1")},
	}
	ctx := ctxWithCardLoader(authedCtx("u-1"), cards)
	resp := gqlRequest(t, srv, ctx, myLearningStatsDiagnosticQuery)

	if errs, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	stats, _ := data["myLearningStats"].(map[string]any)
	if stats == nil {
		t.Fatalf("expected data.myLearningStats, got nil; response: %v", resp)
	}

	streak, _ := stats["studyStreak"].(map[string]any)
	if streak["days"] != float64(5) || streak["throughPreviousDay"] != true {
		t.Fatalf("unexpected studyStreak: %v", streak)
	}
	windows, _ := stats["performanceWindows"].(map[string]any)
	if windows == nil {
		t.Fatalf("expected performanceWindows, got nil; response: %v", resp)
	}
	wants := map[string]map[string]float64{
		"days365": {"retentionRate": 0.91, "successRate": 0.81, "avgDifficulty": 0.41, "reviewCount": 365, "knownReviewCount": 300},
		"days30":  {"retentionRate": 0.92, "successRate": 0.82, "avgDifficulty": 0.42, "reviewCount": 30, "knownReviewCount": 25},
		"days7":   {"retentionRate": 0.93, "successRate": 0.83, "avgDifficulty": 0.43, "reviewCount": 7, "knownReviewCount": 0},
	}
	for name, want := range wants {
		perf, _ := windows[name].(map[string]any)
		if perf == nil {
			t.Fatalf("expected %s performance metrics, got nil; response: %v", name, resp)
		}
		for field, value := range want {
			if perf[field] != value {
				t.Fatalf("%s.%s = %v, want %v; metrics: %v", name, field, perf[field], value, perf)
			}
		}
	}

	struggling, _ := stats["strugglingCards"].([]any)
	if len(struggling) != 2 {
		t.Fatalf("expected 2 struggling cards, got %d; response: %v", len(struggling), resp)
	}

	sc0, _ := struggling[0].(map[string]any)
	if sc0["lapses"] != float64(5) {
		t.Fatalf("struggling card 0 mismatch: %v", sc0)
	}
	card0, _ := sc0["card"].(map[string]any)
	if card0 == nil || card0["id"] != "card-1" || card0["front"] != "alpha" {
		t.Fatalf("expected struggling card 0 hydrated {id: card-1, front: alpha}, got %v", card0)
	}

	sc1, _ := struggling[1].(map[string]any)
	if sc1["lapses"] != float64(3) {
		t.Fatalf("struggling card 1 mismatch: %v", sc1)
	}
	card1, _ := sc1["card"].(map[string]any)
	if card1 == nil || card1["id"] != "card-2" || card1["front"] != "beta" {
		t.Fatalf("expected struggling card 1 hydrated {id: card-2, front: beta}, got %v", card1)
	}
}

func TestMyLearningStats_NoLapses_ReturnsEmptyStrugglingCards(t *testing.T) {
	t.Parallel()

	mock := &mockStatsUsecase{
		result: &usecase.LearningStatsResult{
			Mastery:         service.MasteryBreakdown{TotalStudied: 2},
			StrugglingCards: []domain.StrugglingCard{},
		},
	}
	srv := newStatsSrv(mock)

	ctx := ctxWithCardLoader(authedCtx("u-1"), map[string]*domain.Card{})
	resp := gqlRequest(t, srv, ctx, myLearningStatsDiagnosticQuery)

	if errs, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", errs)
	}
	data, _ := resp["data"].(map[string]any)
	stats, _ := data["myLearningStats"].(map[string]any)
	struggling, ok := stats["strugglingCards"].([]any)
	if !ok {
		t.Fatalf("expected strugglingCards array, got %v", stats["strugglingCards"])
	}
	if len(struggling) != 0 {
		t.Fatalf("expected empty strugglingCards, got %d entries", len(struggling))
	}
}

func TestMyLearningStats_StrugglingCardLoadError_ReturnsInternal(t *testing.T) {
	t.Parallel()

	mock := &mockStatsUsecase{
		result: &usecase.LearningStatsResult{
			StrugglingCards: []domain.StrugglingCard{{CardID: "card-1", Lapses: 2}},
		},
	}
	srv := newStatsSrv(mock)

	ctx := ctxWithCardLoaderError(authedCtx("u-1"), errors.New("db down"))
	resp := gqlRequest(t, srv, ctx, myLearningStatsDiagnosticQuery)

	code := errCode(t, resp)
	if code != string(gqlerr.CodeInternal) {
		t.Fatalf("expected INTERNAL for a generic Card loader error, got %q", code)
	}
}
