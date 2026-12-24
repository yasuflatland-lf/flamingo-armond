package resolver_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"

	"backend/graph/generated"
	"backend/graph/resolver"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase"
)

type swipeCardRepo struct {
	lockSwipeTargetTxResult repository.SwipeTarget
	lockSwipeTargetTxErr    error
}

func (m *swipeCardRepo) LockSwipeTargetTx(_ context.Context, _ repository.Tx, _ domain.CardID, _ domain.CardgroupID, _ domain.UserID) (repository.SwipeTarget, error) {
	return m.lockSwipeTargetTxResult, m.lockSwipeTargetTxErr
}

type swipeCGRepo struct {
	findByIDResult *domain.Cardgroup
	findByIDErr    error
}

func (m *swipeCGRepo) FindByID(_ context.Context, _ domain.CardgroupID) (*domain.Cardgroup, error) {
	return m.findByIDResult, m.findByIDErr
}

type swipeRecordRepo struct {
	saveReviewErr error
}

func (m *swipeRecordRepo) SaveReviewTx(_ context.Context, _ repository.Tx, _ domain.CardReview) error {
	return m.saveReviewErr
}

type userCardFSRSRepo struct {
	findByIDsTxResult map[string]*domain.UserCardFSRS
	findByIDsTxErr    error
}

func (m *userCardFSRSRepo) FindByUserAndCardIDsTx(_ context.Context, _ repository.Tx, _ string, _ []string) (map[string]*domain.UserCardFSRS, error) {
	return m.findByIDsTxResult, m.findByIDsTxErr
}

type fixedSwipeUsecase struct {
	outcome usecase.HandleSwipeOutcome
}

func (m fixedSwipeUsecase) HandleSwipe(_ context.Context, _ usecase.HandleSwipeInput) (usecase.HandleSwipeOutcome, error) {
	return m.outcome, nil
}

func swipeFakeTx() func(context.Context, func(repository.Tx) error) error {
	return func(_ context.Context, fn func(repository.Tx) error) error {
		return fn(nil)
	}
}

func newSwipeSrv(
	cardRepo usecase.CardRepoForSwipe,
	cgRepo usecase.CardgroupRepoForSwipe,
	swipeRepo usecase.SwipeRecordRepoForSwipe,
	userFSRSRepo usecase.UserCardFSRSRepoForSwipe,
) *handler.Server {
	swipeUC := usecase.NewSwipeUsecase(
		swipeFakeTx(),
		cardRepo,
		cgRepo,
		swipeRepo,
		nil,
		userFSRSRepo,
		newDiscardLogger(),
	)
	r := resolver.NewResolver(nil, nil, nil, swipeUC, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})
	return srv
}

func handleSwipeMutation(cardID, cardgroupID string, rating int) string {
	b, _ := json.Marshal(map[string]any{
		"query": `mutation($input: HandleSwipeInput!) {
			handleSwipe(input: $input) {
				__typename
				... on HandleSwipeSuccess { cardId counted }
				... on InputValidationError { field message }
			}
		}`,
		"variables": map[string]any{
			"input": map[string]any{
				"cardId":      cardID,
				"cardgroupId": cardgroupID,
				"rating":      rating,
			},
		},
	})
	return string(b)
}

func TestResolver_HandleSwipe_HappyPath(t *testing.T) {
	t.Parallel()

	card := repository.SwipeTarget{CardID: testCardID, CardgroupID: testCardgroupID}

	cardRepo := &swipeCardRepo{
		lockSwipeTargetTxResult: card,
	}
	cgRepo := &swipeCGRepo{
		findByIDResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u-1"},
	}
	swipeRepo := &swipeRecordRepo{}
	fsrsRepo := &userCardFSRSRepo{
		findByIDsTxResult: map[string]*domain.UserCardFSRS{},
	}

	srv := newSwipeSrv(cardRepo, cgRepo, swipeRepo, fsrsRepo)

	resp := gqlRequest(t, srv, authedCtx("u-1"), handleSwipeMutation(testCardID, testCardgroupID, 1))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["handleSwipe"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.handleSwipe, got nil; response: %v", resp)
	}
	if payload["__typename"] != "HandleSwipeSuccess" {
		t.Fatalf("expected __typename=HandleSwipeSuccess, got %v; response: %v", payload["__typename"], resp)
	}
	if payload["cardId"] != testCardID {
		t.Fatalf("expected cardId=%s, got %v; response: %v", testCardID, payload["cardId"], resp)
	}
	if payload["counted"] != true {
		t.Fatalf("expected counted=true, got %v; response: %v", payload["counted"], resp)
	}
}

func TestResolver_HandleSwipe_NotCounted(t *testing.T) {
	t.Parallel()

	swipeUC := fixedSwipeUsecase{outcome: usecase.HandleSwipeOutcome{
		Swipe: &usecase.SwipeOutput{CardID: testCardID, Counted: false},
	}}
	r := resolver.NewResolver(nil, nil, nil, swipeUC, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.AddTransport(transport.POST{})

	resp := gqlRequest(t, srv, authedCtx("u-1"), handleSwipeMutation(testCardID, testCardgroupID, 1))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors: %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["handleSwipe"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.handleSwipe, got nil; response: %v", resp)
	}
	if payload["__typename"] != "HandleSwipeSuccess" {
		t.Fatalf("expected __typename=HandleSwipeSuccess, got %v; response: %v", payload["__typename"], resp)
	}
	if payload["cardId"] != testCardID {
		t.Fatalf("expected cardId=%s, got %v; response: %v", testCardID, payload["cardId"], resp)
	}
	if payload["counted"] != false {
		t.Fatalf("expected counted=false, got %v; response: %v", payload["counted"], resp)
	}
}

func TestResolver_HandleSwipe_InputValidation(t *testing.T) {
	t.Parallel()

	cardRepo := &swipeCardRepo{}
	cgRepo := &swipeCGRepo{
		findByIDResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u-1"},
	}
	swipeRepo := &swipeRecordRepo{}
	fsrsRepo := &userCardFSRSRepo{}

	srv := newSwipeSrv(cardRepo, cgRepo, swipeRepo, fsrsRepo)

	resp := gqlRequest(t, srv, authedCtx("u-1"), handleSwipeMutation(testCardID, testCardgroupID, 999))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors (validation should come as data): %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["handleSwipe"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.handleSwipe, got nil; response: %v", resp)
	}
	if payload["__typename"] != "InputValidationError" {
		t.Fatalf("expected __typename=InputValidationError, got %v; response: %v", payload["__typename"], resp)
	}
	if payload["field"] != "rating" {
		t.Fatalf("expected field=rating, got %v", payload["field"])
	}
	if payload["message"] == nil || payload["message"] == "" {
		t.Fatalf("expected non-empty message in InputValidationError, got %v", payload["message"])
	}
}

func TestResolver_HandleSwipe_CardNotFound_InputValidation(t *testing.T) {
	t.Parallel()

	cardRepo := &swipeCardRepo{
		lockSwipeTargetTxErr: repository.ErrNotFound,
	}
	cgRepo := &swipeCGRepo{
		findByIDResult: &domain.Cardgroup{ID: testCardgroupID, OwnerID: "u-1"},
	}
	swipeRepo := &swipeRecordRepo{}
	fsrsRepo := &userCardFSRSRepo{}

	srv := newSwipeSrv(cardRepo, cgRepo, swipeRepo, fsrsRepo)

	resp := gqlRequest(t, srv, authedCtx("u-1"), handleSwipeMutation(testCardID, testCardgroupID, 1))

	if _, hasErrs := resp["errors"]; hasErrs {
		t.Fatalf("unexpected errors (validation should come as data): %v", resp["errors"])
	}
	data, _ := resp["data"].(map[string]any)
	payload, _ := data["handleSwipe"].(map[string]any)
	if payload == nil {
		t.Fatalf("expected data.handleSwipe, got nil; response: %v", resp)
	}
	if payload["__typename"] != "InputValidationError" {
		t.Fatalf("expected __typename=InputValidationError, got %v; response: %v", payload["__typename"], resp)
	}
	if payload["field"] != "cardId" {
		t.Fatalf("expected field=cardId, got %v", payload["field"])
	}
	if payload["message"] != "card not found" {
		t.Fatalf("expected message=%q, got %v", "card not found", payload["message"])
	}
}
