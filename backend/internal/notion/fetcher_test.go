package notion

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jomei/notionapi"
	"pgregory.net/rapid"
)

type stubBlockService struct {
	t         *testing.T
	responses map[notionapi.BlockID][]*notionapi.GetChildrenResponse
	err       error
	errs      map[notionapi.BlockID]error
	calls     []notionapi.BlockID
}

func (s *stubBlockService) GetChildren(_ context.Context, id notionapi.BlockID, _ *notionapi.Pagination) (*notionapi.GetChildrenResponse, error) {
	s.calls = append(s.calls, id)
	if s.err != nil {
		return nil, s.err
	}
	if err := s.errs[id]; err != nil {
		return nil, err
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

	boom := errors.New("blocks down")
	blocks := &stubBlockService{t: t, err: boom}

	_, err := (&APIClientFetcher{blocks: blocks}).FetchPages(context.Background(), []string{"page-1"})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	// The runbook keys on "fetch block children" to locate failures in production logs.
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

type stubBlock struct {
	notionapi.BasicBlock
}

func (b stubBlock) GetRichTextString() string {
	return string(b.ID)
}

func testBlock(id notionapi.BlockID, typ notionapi.BlockType, hasChildren bool) notionapi.Block {
	return stubBlock{notionapi.BasicBlock{ID: id, Type: typ, HasChildren: hasChildren}}
}

func children(blocks ...notionapi.Block) *notionapi.GetChildrenResponse {
	return &notionapi.GetChildrenResponse{Results: blocks}
}

func (s *stubBlockService) checkPage(wantText string, wantCalls ...notionapi.BlockID) {
	s.t.Helper()
	pages, err := (&APIClientFetcher{blocks: s}).FetchPages(context.Background(), []string{"page-1"})
	if err != nil {
		s.t.Fatalf("FetchPages: %v", err)
	}
	if len(pages) != 1 || pages[0].Text != wantText {
		s.t.Errorf("pages = %+v, want one page with text %q", pages, wantText)
	}
	if !slices.Equal(s.calls, wantCalls) {
		s.t.Errorf("calls = %v, want %v", s.calls, wantCalls)
	}
}

func TestFetcherFetchPages_FollowsChildrenOfImportedBlocks(t *testing.T) {
	t.Parallel()

	blocks := &stubBlockService{t: t, responses: map[notionapi.BlockID][]*notionapi.GetChildrenResponse{
		"page-1": {children(
			testBlock("b1", notionapi.BlockTypeBulletedListItem, true),
			testBlock("p2", notionapi.BlockTypeParagraph, false),
		)},
		"b1": {children(testBlock("n1", notionapi.BlockTypeNumberedListItem, true))},
		"n1": {children(testBlock("p1", notionapi.BlockTypeParagraph, false))},
	}}
	blocks.checkPage("b1\nn1\np1\np2", "page-1", "b1", "n1")
}

func TestFetcherFetchPages_DoesNotFetchChildrenOfOtherBlocks(t *testing.T) {
	t.Parallel()

	for _, typ := range []notionapi.BlockType{
		notionapi.BlockTypeToggle,
		notionapi.BlockTypeToDo,
		notionapi.BlockTypeHeading1,
		notionapi.BlockTypeTableBlock,
		notionapi.BlockTypeQuote,
		notionapi.BlockTypeCallout,
		notionapi.BlockTypeColumnList,
	} {
		t.Run(string(typ), func(t *testing.T) {
			blocks := &stubBlockService{t: t, responses: map[notionapi.BlockID][]*notionapi.GetChildrenResponse{
				"page-1": {children(testBlock("ignored", typ, true))},
			}}
			blocks.checkPage("", "page-1")
		})
	}
}

func TestFetcherFetchPages_OtherBlockNestedUnderImportedBlockIsIgnored(t *testing.T) {
	t.Parallel()

	blocks := &stubBlockService{t: t, responses: map[notionapi.BlockID][]*notionapi.GetChildrenResponse{
		"page-1": {children(testBlock("b1", notionapi.BlockTypeBulletedListItem, true))},
		"b1":     {children(testBlock("ignored", notionapi.BlockTypeToggle, true))},
	}}
	blocks.checkPage("b1", "page-1", "b1")
}

func TestFetcherFetchPages_PaginatesNestedChildren(t *testing.T) {
	t.Parallel()

	first := children(testBlock("first", notionapi.BlockTypeParagraph, false))
	first.HasMore = true
	first.NextCursor = "next"
	blocks := &stubBlockService{t: t, responses: map[notionapi.BlockID][]*notionapi.GetChildrenResponse{
		"page-1": {children(testBlock("p1", notionapi.BlockTypeParagraph, true))},
		"p1":     {first, children(testBlock("second", notionapi.BlockTypeParagraph, false))},
	}}
	blocks.checkPage("p1\nfirst\nsecond", "page-1", "p1", "p1")
}

func TestFetcherFetchPages_NestedFetchErrorAbortsSync(t *testing.T) {
	t.Parallel()

	boom := errors.New("nested fetch failed")
	blocks := &stubBlockService{
		t: t,
		responses: map[notionapi.BlockID][]*notionapi.GetChildrenResponse{
			"page-1": {children(testBlock("p1", notionapi.BlockTypeParagraph, false))},
			"page-2": {children(testBlock("b1", notionapi.BlockTypeBulletedListItem, true))},
		},
		errs: map[notionapi.BlockID]error{"b1": boom},
	}
	pages, err := (&APIClientFetcher{blocks: blocks}).FetchPages(context.Background(), []string{"page-1", "page-2"})
	if !errors.Is(err, boom) || len(pages) != 0 {
		t.Errorf("FetchPages = (%+v, %v), want no pages and nested fetch error", pages, err)
	}
	if want := []notionapi.BlockID{"page-1", "page-2", "b1"}; !slices.Equal(blocks.calls, want) {
		t.Errorf("calls = %v, want %v", blocks.calls, want)
	}
}

func TestFetcherFetchPages_ImportedBlockWithoutChildrenCostsNoExtraRequest(t *testing.T) {
	t.Parallel()

	blocks := &stubBlockService{t: t, responses: map[notionapi.BlockID][]*notionapi.GetChildrenResponse{
		"page-1": {children(
			testBlock("p1", notionapi.BlockTypeParagraph, false),
			testBlock("b1", notionapi.BlockTypeBulletedListItem, false),
			testBlock("n1", notionapi.BlockTypeNumberedListItem, false),
		)},
	}}
	blocks.checkPage("p1\nb1\nn1", "page-1")
}

type cursorBlockService struct {
	pages   [][]notionapi.Block
	visited map[notionapi.Cursor]bool
	calls   []notionapi.Pagination
	t       interface{ Fatalf(string, ...any) }
}

func (s *cursorBlockService) GetChildren(_ context.Context, _ notionapi.BlockID, p *notionapi.Pagination) (*notionapi.GetChildrenResponse, error) {
	s.calls = append(s.calls, *p)
	cursor := p.StartCursor
	if s.visited[cursor] {
		s.t.Fatalf("repeated cursor %q", cursor)
	}
	s.visited[cursor] = true
	index := 0
	if cursor != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(string(cursor), "c"))
		if err != nil || n < 1 || n >= len(s.pages) || string(cursor) != "c"+strconv.Itoa(n) {
			s.t.Fatalf("unknown cursor %q", cursor)
		}
		index = n
	}
	res := &notionapi.GetChildrenResponse{Results: s.pages[index]}
	if index+1 < len(s.pages) {
		res.HasMore = true
		res.NextCursor = "c" + strconv.Itoa(index+1)
	}
	return res, nil
}

func TestFetchBlockChildren_Property_ReturnsEveryBlockInOrder(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		blocks := make([]notionapi.Block, rapid.IntRange(0, 250).Draw(t, "count"))
		for i := range blocks {
			blocks[i] = &notionapi.ParagraphBlock{BasicBlock: notionapi.BasicBlock{Type: notionapi.BlockTypeParagraph}}
		}
		stub := &cursorBlockService{t: t, visited: make(map[notionapi.Cursor]bool)}
		if len(blocks) == 0 {
			stub.pages = append(stub.pages, blocks)
		}
		for start := 0; start < len(blocks); {
			end := start + rapid.IntRange(1, len(blocks)-start).Draw(t, "page size")
			stub.pages = append(stub.pages, blocks[start:end])
			start = end
		}

		fetcher := &APIClientFetcher{blocks: stub}
		got, err := fetcher.fetchBlockChildren(context.Background(), "page")
		if err != nil {
			t.Fatalf("fetchBlockChildren: %v", err)
		}
		if !slices.Equal(got, blocks) {
			t.Fatalf("expected %d original blocks in order, got %d", len(blocks), len(got))
		}
		if len(stub.calls) != len(stub.pages) {
			t.Fatalf("got %d calls for %d pages", len(stub.calls), len(stub.pages))
		}
		var want notionapi.Cursor
		for i, call := range stub.calls {
			if call.StartCursor != want || call.PageSize != 100 {
				t.Fatalf("call %d: got %+v, want cursor %q and page size 100", i, call, want)
			}
			want = notionapi.Cursor("c" + strconv.Itoa(i+1))
		}
	})
}
