package notion

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jomei/notionapi"
)

type stubBlockService struct {
	t         *testing.T
	responses map[notionapi.BlockID][]*notionapi.GetChildrenResponse
	err       error
	calls     []notionapi.BlockID
}

func (s *stubBlockService) GetChildren(_ context.Context, id notionapi.BlockID, _ *notionapi.Pagination) (*notionapi.GetChildrenResponse, error) {
	s.calls = append(s.calls, id)
	if s.err != nil {
		return nil, s.err
	}
	if len(s.responses[id]) == 0 {
		s.t.Fatalf("stubBlockService: unexpected GetChildren call for id=%q (responses exhausted)", id)
	}
	resp := s.responses[id][0]
	s.responses[id] = s.responses[id][1:]
	return resp, nil
}

func TestFetcherFetchPages(t *testing.T) {
	t.Parallel()

	blocks := &stubBlockService{t: t, responses: map[notionapi.BlockID][]*notionapi.GetChildrenResponse{
		"page-1": {
			{
				Results: []notionapi.Block{
					&notionapi.ParagraphBlock{
						BasicBlock: notionapi.BasicBlock{Type: notionapi.BlockTypeParagraph},
						Paragraph: notionapi.Paragraph{
							RichText: []notionapi.RichText{{PlainText: "ulcers \u6f70\u760d"}},
						},
					},
				},
				HasMore:    true,
				NextCursor: "next",
			},
			{
				Results: []notionapi.Block{
					&notionapi.ParagraphBlock{
						BasicBlock: notionapi.BasicBlock{Type: notionapi.BlockTypeParagraph},
						Paragraph: notionapi.Paragraph{
							RichText: []notionapi.RichText{{PlainText: "wayside \u8def\u7aef"}},
						},
					},
				},
			},
		},
	}}

	out, err := (&APIClientFetcher{blocks: blocks}).FetchPages(context.Background(), []string{" page-1 "})
	if err != nil {
		t.Fatalf("FetchPages: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("len(out) = %d, want 1", len(out))
	}
	if out[0].ID != "page-1" {
		t.Fatalf("ID = %q, want page-1", out[0].ID)
	}
	wantText := "ulcers \u6f70\u760d\nwayside \u8def\u7aef"
	if out[0].Text != wantText {
		t.Fatalf("Text = %q, want %q", out[0].Text, wantText)
	}
	if len(blocks.calls) != 2 {
		t.Fatalf("block calls = %d, want 2", len(blocks.calls))
	}
}

func TestFetcherFetchPagesEmptyAndWhitespaceSkipped(t *testing.T) {
	t.Parallel()

	blocks := &stubBlockService{t: t, responses: map[notionapi.BlockID][]*notionapi.GetChildrenResponse{
		"real-id": {{Results: nil}},
	}}

	out, err := (&APIClientFetcher{blocks: blocks}).FetchPages(
		context.Background(),
		[]string{"", "   ", "real-id"},
	)
	if err != nil {
		t.Fatalf("FetchPages: %v", err)
	}
	if len(out) != 1 || out[0].ID != "real-id" {
		t.Fatalf("out = %+v, want one page (real-id)", out)
	}
	if len(blocks.calls) != 1 {
		t.Fatalf("block calls = %d, want 1 — empty/whitespace IDs must skip GetChildren", len(blocks.calls))
	}
}

func TestFetcherFetchPagesEmptySliceShortCircuits(t *testing.T) {
	t.Parallel()

	blocks := &stubBlockService{t: t}

	out, err := (&APIClientFetcher{blocks: blocks}).FetchPages(context.Background(), nil)
	if err != nil {
		t.Fatalf("FetchPages: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("out = %+v, want empty", out)
	}
	if len(blocks.calls) != 0 {
		t.Fatalf("block calls = %d, want 0 for empty IDs", len(blocks.calls))
	}
}

func TestFetcherAbortOnBlockChildrenError(t *testing.T) {
	t.Parallel()

	// When block children fetch fails, the wrap must
	// carry "fetch block children" so operators can locate the failure
	// point in production logs.
	boom := errors.New("blocks down")
	blocks := &stubBlockService{t: t, err: boom}

	_, err := (&APIClientFetcher{blocks: blocks}).FetchPages(context.Background(), []string{"page-1"})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	// The wrap message should call out block children specifically — this is
	// what the runbook keys on. Substring assertion rather than eris chain
	// shape because eris.Wrapf wraps `fetch block children %s` here.
	if got := err.Error(); !strings.Contains(got, "fetch block children") {
		t.Fatalf("err = %q, want substring 'fetch block children'", got)
	}
}

func TestFetcherAbortOnFetchError(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")
	blocks := &stubBlockService{t: t, err: boom}

	_, err := (&APIClientFetcher{blocks: blocks}).FetchPages(context.Background(), []string{"page-1", "page-2"})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if len(blocks.calls) != 1 || blocks.calls[0] != "page-1" {
		t.Fatalf("block calls = %v, want only page-1", blocks.calls)
	}
	if got := err.Error(); !strings.Contains(got, "page-1") {
		t.Fatalf("err = %q, want substring 'page-1'", got)
	}
}
