package resolver_test

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"

	"github.com/stretchr/testify/require"

	"backend/graph/generated"
	"backend/graph/resolver"
	"backend/internal/domain"
	"backend/internal/domain/service"
	"backend/internal/loader"
	"backend/internal/repository"
	"backend/internal/usecase"
)

type cardMockRepo struct {
	deleteByIDsResult int64
	findDueRows       domain.LearnQueueCandidates
	findDueErr        error
	findDueLimit      int
	findPracticeRows  []domain.DueCard
	findPracticeErr   error
	findPracticeLimit int

	findByIDResult *domain.Card
	updateCalled   bool
	updateResult   *domain.Card
}

func (m *cardMockRepo) FindByID(_ context.Context, _ string) (*domain.Card, error) {
	return m.findByIDResult, nil
}
func (m *cardMockRepo) FindDueCardsForUser(_ context.Context, _ domain.UserID, _ domain.CardgroupID, _ domain.LearnWindow, limit int) (domain.LearnQueueCandidates, error) {
	m.findDueLimit = limit
	return m.findDueRows, m.findDueErr
}
func (m *cardMockRepo) FindPracticeCardsForUser(_ context.Context, _ domain.UserID, _ domain.CardgroupID, _ time.Time, limit int) ([]domain.DueCard, error) {
	m.findPracticeLimit = limit
	return m.findPracticeRows, m.findPracticeErr
}
func (m *cardMockRepo) FindPageByCardgroup(
	_ context.Context,
	_ string,
	_ *repository.CardCursor,
	_ int,
	_ *string,
) ([]*domain.Card, error) {
	return nil, nil
}

func (m *cardMockRepo) CountByCardgroup(ctx context.Context, cardgroupID string, search *string) (int64, error) {
	return 0, nil
}
func (m *cardMockRepo) FindByCardgroupAndFront(_ context.Context, _, _ string) (*domain.Card, error) {
	return nil, nil
}
func (m *cardMockRepo) Create(_ context.Context, _ *domain.Card) error { return nil }
func (m *cardMockRepo) Update(_ context.Context, _ string, _ repository.CardUpdate) (*domain.Card, error) {
	m.updateCalled = true
	return m.updateResult, nil
}
func (m *cardMockRepo) Delete(_ context.Context, _ string) error { return nil }
func (m *cardMockRepo) DeleteByIDs(
	_ context.Context, _ string, _ []string,
) (int64, error) {
	return m.deleteByIDsResult, nil
}

type cardMockCGRepo struct {
	findResult *domain.Cardgroup
}

func (m *cardMockCGRepo) FindByID(_ context.Context, _ string) (*domain.Cardgroup, error) {
	return m.findResult, nil
}

type learnUserPrefsStub struct{}

func (learnUserPrefsStub) Load(_ context.Context, _ string) (*domain.UserPreference, error) {
	return nil, nil
}

type duplicateCardMockRepo struct {
	cardMockRepo
	existingCard *domain.Card
}

func (m *duplicateCardMockRepo) Create(_ context.Context, _ *domain.Card) error {
	return repository.ErrCardDuplicateFront
}

func (m *duplicateCardMockRepo) FindByCardgroupAndFront(_ context.Context, _, _ string) (*domain.Card, error) {
	return m.existingCard, nil
}

func newCardSrv(
	cardRepo usecase.CardRepository,
	cgRepo usecase.CardgroupRepositoryForCard,
) *handler.Server {
	cardUC := usecase.NewCardUsecase(cardRepo, cgRepo, newDiscardLogger())
	r := resolver.NewResolver(nil, nil, cardUC, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

func newLearnSrv(cardRepo *cardMockRepo, cgRepo *cardMockCGRepo) *handler.Server {
	learnUC := usecase.NewLearnUsecase(
		cardRepo,
		cgRepo,
		learnUserPrefsStub{},
		service.NewOrderingPolicy(),
		20,
		100,
		nil,
	)
	r := resolver.NewResolver(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, learnUC, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

func errExtensions(t *testing.T, resp map[string]any) map[string]any {
	t.Helper()
	errs, ok := resp["errors"].([]any)
	if !ok || len(errs) == 0 {
		t.Fatalf("expected errors in response, got %v", resp)
	}
	ext, _ := errs[0].(map[string]any)["extensions"].(map[string]any)
	return ext
}

func TestResolver_DeleteCards_HappyPath(t *testing.T) {
	t.Parallel()

	srv := newCardSrv(
		&cardMockRepo{deleteByIDsResult: 2},
		&cardMockCGRepo{},
	)

	// Malformed IDs would be filtered out before the repository call.
	body := `{"query":"mutation { deleteCards(ids: [\"018f0000-0000-7000-8000-000000000001\",\"018f0000-0000-7000-8000-000000000002\"]) }"}`
	resp := gqlRequest(t, srv, authedCtx("u1"), body)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	got, ok := data["deleteCards"].(float64)
	if !ok {
		t.Fatalf("expected data.deleteCards to be numeric, got %T %v",
			data["deleteCards"], data["deleteCards"])
	}
	if int(got) != 2 {
		t.Fatalf("expected data.deleteCards == 2, got %v", got)
	}
}

type countingScheduleReader struct {
	calls    atomic.Int32
	reviewed *domain.UserCardFSRS
}

func (r *countingScheduleReader) FindByUserAndCardIDs(context.Context, string, []string) (map[string]*domain.UserCardFSRS, error) {
	r.calls.Add(1)
	return map[string]*domain.UserCardFSRS{r.reviewed.CardID: r.reviewed}, nil
}

func TestResolver_LearnNextDueCards_DoesNotReloadSchedules(t *testing.T) {
	t.Parallel()
	assertSchedulesNotReloaded(t, "learnNextDueCards")
}

func TestResolver_PracticeTodaysCards_DoesNotReloadSchedules(t *testing.T) {
	t.Parallel()
	assertSchedulesNotReloaded(t, "practiceTodaysCards")
}

func assertSchedulesNotReloaded(t *testing.T, field string) {
	t.Helper()
	created := time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)
	reviewed := domain.NewUserCardFSRSForNewCard("u1", "reviewed", created)
	reviewed.State.Phase = domain.FSRSPhaseReview
	reviewed.State.Due = created.Add(24 * time.Hour)
	rows := []domain.DueCard{
		{Card: &domain.Card{ID: "reviewed", CreatedAt: created}, Schedule: reviewed},
		{Card: &domain.Card{ID: "unseen", CreatedAt: created}},
	}
	srv := newLearnSrv(&cardMockRepo{findDueRows: domain.LearnQueueCandidates{StrongestReviews: rows}, findPracticeRows: rows}, &cardMockCGRepo{findResult: &domain.Cardgroup{ID: "cg1", OwnerID: "u1"}})
	reader := &countingScheduleReader{reviewed: reviewed}
	ctx := loader.WithContext(authedCtx("u1"), loader.NewWithUserCardFSRS(nil, nil, nil, nil, nil, reader, "u1"))
	body := `{"query":"{ ` + field + `(cardgroupId: \"cg1\", limit: 5) { id userCardState { state due } } }"}`
	resp := gqlRequest(t, srv, ctx, body)
	require.NotContains(t, resp, "errors")
	cards := resp["data"].(map[string]any)[field]
	require.ElementsMatch(t, []any{
		map[string]any{"id": "reviewed", "userCardState": map[string]any{"state": float64(domain.FSRSPhaseReview), "due": reviewed.State.Due.Format(time.RFC3339)}},
		map[string]any{"id": "unseen", "userCardState": map[string]any{"state": float64(domain.FSRSPhaseNew), "due": created.Format(time.RFC3339)}},
	}, cards)
	require.Zero(t, reader.calls.Load(), "loader repository calls")
}

func TestResolver_LearnNextDueCards_ReturnsDueCards(t *testing.T) {
	t.Parallel()

	c1 := &domain.Card{
		ID:          "c1",
		CardgroupID: domain.CardgroupID("cg1"),
		CardFace: domain.CardFace{
			Front: "front",
			Back:  "back",
		},
	}
	cardRepo := &cardMockRepo{
		findDueRows: domain.LearnQueueCandidates{StrongestReviews: []domain.DueCard{{Card: c1}}},
	}
	srv := newLearnSrv(
		cardRepo,
		&cardMockCGRepo{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
	)

	body := `{"query":"query($cardgroupId: ID!, $limit: Int!) { learnNextDueCards(cardgroupId: $cardgroupId, limit: $limit) { id front back cardgroupId } }","variables":{"cardgroupId":"cg1","limit":5}}`
	resp := gqlRequest(t, srv, authedCtx("u1"), body)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	cards, ok := data["learnNextDueCards"].([]any)
	if !ok || len(cards) != 1 {
		t.Fatalf("expected one card, got %T %v", data["learnNextDueCards"], data["learnNextDueCards"])
	}
	card, _ := cards[0].(map[string]any)
	if card["id"] != "c1" || card["front"] != "front" {
		t.Fatalf("unexpected card payload: %v", card)
	}
	if cardRepo.findDueLimit != 5 {
		t.Fatalf("expected limit 5, got %d", cardRepo.findDueLimit)
	}
}

func TestResolver_CreateCard_DuplicateFront_ReturnsCardDuplicateFrontError(t *testing.T) {
	t.Parallel()

	cgRepo := &cardMockCGRepo{
		findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"},
	}
	cardRepo := &duplicateCardMockRepo{
		existingCard: &domain.Card{
			ID:          "ex-1",
			CardgroupID: domain.CardgroupID("cg1"),
			CardFace: domain.CardFace{
				Front: "Question",
				Back:  "existing back",
			},
		},
	}
	srv := newCardSrv(cardRepo, cgRepo)

	mutation := map[string]any{
		"query": `mutation($input: NewCardInput!) {
			createCard(input: $input) {
				__typename
				... on CardDuplicateFrontError {
					message
					existingCardId
					existingBack
				}
			}
		}`,
		"variables": map[string]any{
			"input": map[string]any{
				"cardgroupId": "cg1",
				"front":       "Question",
				"back":        "Answer",
			},
		},
	}
	bodyBytes, _ := json.Marshal(mutation)
	resp := gqlRequest(t, srv, authedCtx("u1"), string(bodyBytes))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	result, _ := data["createCard"].(map[string]any)
	if result == nil {
		t.Fatalf("expected data.createCard, got nil; full response: %v", resp)
	}

	typeName, _ := result["__typename"].(string)
	if typeName != "CardDuplicateFrontError" {
		t.Fatalf("expected __typename=CardDuplicateFrontError, got %q", typeName)
	}
	existingCardID, _ := result["existingCardId"].(string)
	if existingCardID != "ex-1" {
		t.Fatalf("expected existingCardId=ex-1, got %q", existingCardID)
	}
	existingBack, _ := result["existingBack"].(string)
	if existingBack != "existing back" {
		t.Fatalf("expected existingBack=\"existing back\", got %q", existingBack)
	}
	message, _ := result["message"].(string)
	if message == "" {
		t.Fatalf("expected non-empty message, got empty string")
	}
}

func newUpdateCardSrv(cardRepo usecase.CardRepository, cgRepo usecase.CardgroupRepositoryForCard) *handler.Server {
	cardUC := usecase.NewCardUsecase(cardRepo, cgRepo, newDiscardLogger())
	r := resolver.NewResolver(nil, nil, cardUC, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

func updateCardMutation(id, front, back string) string {
	b, _ := json.Marshal(map[string]any{
		"query": `mutation($id: ID!, $input: UpdateCardInput!) {
			updateCard(id: $id, input: $input) {
				__typename
				... on UpdateCardSuccess { card { id front back } }
				... on InputValidationError { field message }
			}
		}`,
		"variables": map[string]any{
			"id": id,
			"input": map[string]any{
				"front": front,
				"back":  back,
			},
		},
	})
	return string(b)
}

func TestResolver_UpdateCard_HappyPath(t *testing.T) {
	t.Parallel()

	updatedCard := &domain.Card{ID: "c-1", CardgroupID: domain.CardgroupID("cg-1"), CardFace: domain.CardFace{Front: "NewFront", Back: "NewBack"}}
	cardRepo := &cardMockRepo{
		findByIDResult: &domain.Card{ID: "c-1", CardgroupID: domain.CardgroupID("cg-1"), CardFace: domain.CardFace{Front: "OldFront", Back: "OldBack"}},
		updateResult:   updatedCard,
	}
	cgRepo := &cardMockCGRepo{
		findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"},
	}
	srv := newUpdateCardSrv(cardRepo, cgRepo)

	resp := gqlRequest(t, srv, authedCtx("u-1"), updateCardMutation("c-1", "NewFront", "NewBack"))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["updateCard"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.updateCard, got nil; response: %v", resp)
	}
	if payload["__typename"] != "UpdateCardSuccess" {
		t.Fatalf("expected __typename=UpdateCardSuccess, got %v; response: %v", payload["__typename"], resp)
	}
	card, _ := payload["card"].(map[string]any)
	if card == nil {
		t.Fatalf("expected card in success payload, got nil; response: %v", resp)
	}
	if card["id"] != "c-1" {
		t.Fatalf("expected card.id=c-1, got %v", card["id"])
	}
	if card["front"] != "NewFront" {
		t.Fatalf("expected card.front=NewFront, got %v", card["front"])
	}
}

func TestResolver_UpdateCard_NonOwner_NotFound(t *testing.T) {
	t.Parallel()
	repo := &cardMockRepo{findByIDResult: &domain.Card{ID: "c-1", CardgroupID: "cg-1"}}
	groups := &cardMockCGRepo{findResult: &domain.Cardgroup{ID: "cg-1", OwnerID: "other"}}
	srv := newUpdateCardSrv(repo, groups)
	resp := gqlRequest(t, srv, authedCtx("u-1"), updateCardMutation("c-1", "NewFront", "NewBack"))

	require.NotContains(t, resp, "errors")
	require.Equal(t, map[string]any{
		"updateCard": map[string]any{
			"__typename": "InputValidationError",
			"field":      "id",
			"message":    "card not found",
		},
	}, resp["data"])
	require.False(t, repo.updateCalled)
}

func TestResolver_UpdateCard_InputValidation(t *testing.T) {
	t.Parallel()

	cardRepo := &cardMockRepo{
		findByIDResult: &domain.Card{ID: "c-1", CardgroupID: domain.CardgroupID("cg-1"), CardFace: domain.CardFace{Front: "OldFront", Back: "OldBack"}},
	}
	cgRepo := &cardMockCGRepo{
		findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg-1"), OwnerID: "u-1"},
	}
	srv := newUpdateCardSrv(cardRepo, cgRepo)

	resp := gqlRequest(t, srv, authedCtx("u-1"), updateCardMutation("c-1", "", "SomeBack"))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors (validation should come as data): %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["updateCard"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.updateCard, got nil; response: %v", resp)
	}
	if payload["__typename"] != "InputValidationError" {
		t.Fatalf("expected __typename=InputValidationError, got %v; response: %v", payload["__typename"], resp)
	}
	if payload["field"] == nil || payload["field"] == "" {
		t.Fatalf("expected non-empty field in InputValidationError, got %v", payload["field"])
	}
}

func TestResolver_PracticeTodaysCards_ReturnsCards(t *testing.T) {
	t.Parallel()

	c1 := &domain.Card{ID: "p1", CardgroupID: domain.CardgroupID("cg1"), CardFace: domain.CardFace{Front: "practice front 1", Back: "back 1"}}
	c2 := &domain.Card{ID: "p2", CardgroupID: domain.CardgroupID("cg1"), CardFace: domain.CardFace{Front: "practice front 2", Back: "back 2"}}
	cardRepo := &cardMockRepo{
		findPracticeRows: []domain.DueCard{
			{Card: c1},
			{Card: c2},
		},
	}
	srv := newLearnSrv(
		cardRepo,
		&cardMockCGRepo{findResult: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1"}},
	)

	body := `{"query":"query($cardgroupId: ID!) { practiceTodaysCards(cardgroupId: $cardgroupId) { id front back cardgroupId } }","variables":{"cardgroupId":"cg1"}}`
	resp := gqlRequest(t, srv, authedCtx("u1"), body)

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	cards, ok := data["practiceTodaysCards"].([]any)
	if !ok || len(cards) != 2 {
		t.Fatalf("expected 2 cards, got %T %v", data["practiceTodaysCards"], data["practiceTodaysCards"])
	}
	card0, _ := cards[0].(map[string]any)
	if card0["id"] != "p1" || card0["front"] != "practice front 1" {
		t.Fatalf("unexpected first card payload: %v", card0)
	}
	card1, _ := cards[1].(map[string]any)
	if card1["id"] != "p2" {
		t.Fatalf("unexpected second card id: %v", card1["id"])
	}
	if cardRepo.findPracticeLimit != 100 {
		t.Fatalf("expected captured repo limit 100 (schema default), got %d", cardRepo.findPracticeLimit)
	}
}
