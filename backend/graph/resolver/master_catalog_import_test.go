package resolver

import (
	"context"
	"testing"

	"backend/graph/model"
	"backend/internal/domain"
	"backend/internal/usecase"
)

func TestMutationResolver_ImportMasterCardgroup_Success(t *testing.T) {
	t.Parallel()

	stub := &stubMasterCatalogUC{
		importOut: usecase.ImportMasterOutcome{
			Cardgroup: &domain.Cardgroup{ID: domain.CardgroupID("cg1"), OwnerID: "u1", Name: domain.CardgroupName("Deck")},
		},
	}
	r := &Resolver{MasterCatalogImportUC: stub}

	res, err := r.Mutation().ImportMasterCardgroup(context.Background(), resolverMasterDeckID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stub.gotImport != resolverMasterDeckID {
		t.Fatalf("usecase called with %q, want %q", stub.gotImport, resolverMasterDeckID)
	}
	ok, isOK := res.(model.ImportMasterCardgroupSuccess)
	if !isOK {
		t.Fatalf("expected ImportMasterCardgroupSuccess, got %T", res)
	}
	if ok.Cardgroup == nil || ok.Cardgroup.ID != "cg1" {
		t.Fatalf("expected mapped cardgroup cg1, got %+v", ok.Cardgroup)
	}
}

func TestMutationResolver_ImportMasterCardgroup_NotFound_ReturnsTypedError(t *testing.T) {
	t.Parallel()

	stub := &stubMasterCatalogUC{importOut: usecase.ImportMasterOutcome{NotFound: true}}
	r := &Resolver{MasterCatalogImportUC: stub}

	res, err := r.Mutation().ImportMasterCardgroup(context.Background(), resolverMasterDeckID)
	if err != nil {
		t.Fatalf("not-found must be data, not error; got %v", err)
	}
	notFound, ok := res.(model.MasterNotFoundError)
	if !ok {
		t.Fatalf("expected MasterNotFoundError, got %T", res)
	}
	if notFound.Message == "" {
		t.Fatal("expected a non-empty message")
	}
}

func TestMutationResolver_ImportMasterCardgroup_LimitReached_ReturnsTypedError(t *testing.T) {
	t.Parallel()

	// The client needs both counts to localize the message without another request.
	stub := &stubMasterCatalogUC{
		importOut: usecase.ImportMasterOutcome{
			LimitReached: &usecase.CardgroupLimitInfo{Limit: 5, Current: 5},
		},
	}
	r := &Resolver{MasterCatalogImportUC: stub}

	res, err := r.Mutation().ImportMasterCardgroup(context.Background(), resolverMasterDeckID)
	if err != nil {
		t.Fatalf("limit-reached must be data, not error; got %v", err)
	}
	limit, ok := res.(model.CardgroupLimitReachedError)
	if !ok {
		t.Fatalf("expected CardgroupLimitReachedError, got %T", res)
	}
	if limit.Limit != 5 || limit.Current != 5 {
		t.Fatalf("expected limit=5 current=5, got limit=%d current=%d", limit.Limit, limit.Current)
	}
	if limit.Message == "" {
		t.Fatal("expected a non-empty message")
	}
}
