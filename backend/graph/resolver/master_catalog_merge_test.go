package resolver

import (
	"context"
	"testing"

	"backend/graph/model"
	"backend/internal/domain"
	"backend/internal/usecase"
)

func TestMergeMasterCardgroup_Success(t *testing.T) {
	t.Parallel()

	cg := &domain.Cardgroup{ID: domain.CardgroupID("cg-id"), Name: domain.CardgroupName("My Deck"), OwnerID: "owner"}
	stub := &stubMasterCatalogUC{
		mergeOut: usecase.MergeMasterOutcome{Cardgroup: cg, Added: 5, Updated: 2},
	}
	r := &Resolver{MasterCatalogImportUC: stub}

	got, err := r.Mutation().MergeMasterCardgroup(context.Background(), model.MergeMasterCardgroupInput{
		MasterCardgroupID: "master-id",
		CardgroupID:       "cg-id",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stub.mergeInput != (usecase.MergeMasterInput{MasterCardgroupID: "master-id", CardgroupID: "cg-id"}) {
		t.Fatalf("unexpected merge input: %+v", stub.mergeInput)
	}
	succ, ok := got.(model.MergeMasterCardgroupSuccess)
	if !ok {
		t.Fatalf("expected MergeMasterCardgroupSuccess, got %T", got)
	}
	if succ.AddedCount != 5 {
		t.Fatalf("expected AddedCount 5, got %d", succ.AddedCount)
	}
	if succ.UpdatedCount != 2 {
		t.Fatalf("expected UpdatedCount 2, got %d", succ.UpdatedCount)
	}
	if succ.Cardgroup == nil || succ.Cardgroup.ID != "cg-id" {
		t.Fatalf("expected mapped cardgroup cg-id, got %+v", succ.Cardgroup)
	}
}

func TestMergeMasterCardgroup_NotFound_AsData(t *testing.T) {
	t.Parallel()

	stub := &stubMasterCatalogUC{mergeOut: usecase.MergeMasterOutcome{NotFound: true}}
	r := &Resolver{MasterCatalogImportUC: stub}

	got, err := r.Mutation().MergeMasterCardgroup(context.Background(), model.MergeMasterCardgroupInput{
		MasterCardgroupID: "master-id",
		CardgroupID:       "cg-id",
	})
	if err != nil {
		t.Fatalf("not-found must be data, not error; got %v", err)
	}
	notFound, ok := got.(model.MasterNotFoundError)
	if !ok {
		t.Fatalf("expected MasterNotFoundError, got %T", got)
	}
	if notFound.Message == "" {
		t.Fatal("expected a non-empty message")
	}
}

func TestMergeMasterCardgroupPreview_Success(t *testing.T) {
	t.Parallel()

	stub := &stubMasterCatalogUC{
		previewOut: usecase.PreviewMergeOutcome{Added: 7, Updated: 2},
	}
	r := &Resolver{MasterCatalogImportUC: stub}

	got, err := r.Query().MergeMasterCardgroupPreview(context.Background(), model.MergeMasterCardgroupInput{
		MasterCardgroupID: "master-id",
		CardgroupID:       "cg-id",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stub.mergeInput != (usecase.MergeMasterInput{MasterCardgroupID: "master-id", CardgroupID: "cg-id"}) {
		t.Fatalf("unexpected merge input: %+v", stub.mergeInput)
	}
	pv, ok := got.(model.MergeMasterCardgroupPreview)
	if !ok {
		t.Fatalf("expected MergeMasterCardgroupPreview, got %T", got)
	}
	if pv.AddedCount != 7 || pv.UpdatedCount != 2 {
		t.Fatalf("expected 7/2, got %d/%d", pv.AddedCount, pv.UpdatedCount)
	}
}

func TestMergeMasterCardgroupPreview_NotFound(t *testing.T) {
	t.Parallel()

	stub := &stubMasterCatalogUC{previewOut: usecase.PreviewMergeOutcome{NotFound: true}}
	r := &Resolver{MasterCatalogImportUC: stub}

	got, err := r.Query().MergeMasterCardgroupPreview(context.Background(), model.MergeMasterCardgroupInput{
		MasterCardgroupID: "missing",
		CardgroupID:       "cg-id",
	})
	if err != nil {
		t.Fatalf("not-found must be data, not error; got %v", err)
	}
	if _, ok := got.(model.MasterNotFoundError); !ok {
		t.Fatalf("expected MasterNotFoundError, got %T", got)
	}
}
