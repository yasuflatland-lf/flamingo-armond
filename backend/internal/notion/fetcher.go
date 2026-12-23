package notion

import (
	"context"
	"strings"

	"github.com/jomei/notionapi"
	"github.com/rotisserie/eris"
)

type Page struct {
	ID   string
	Text string
}

type Fetcher interface {
	FetchPages(ctx context.Context, pageIDs []string) ([]Page, error)
}

type blockService interface {
	GetChildren(context.Context, notionapi.BlockID, *notionapi.Pagination) (*notionapi.GetChildrenResponse, error)
}

type APIClientFetcher struct {
	blocks blockService
}

func NewFetcher(token string, cfg RetryConfig) *APIClientFetcher {
	client := notionapi.NewClient(
		notionapi.Token(token),
		notionapi.WithHTTPClient(NewHTTPClient(cfg)),
		notionapi.WithRetry(1),
	)
	return &APIClientFetcher{blocks: client.Block}
}

func (f *APIClientFetcher) FetchPages(ctx context.Context, pageIDs []string) ([]Page, error) {
	if len(pageIDs) == 0 {
		return []Page{}, nil
	}

	out := make([]Page, 0, len(pageIDs))
	for _, rawID := range pageIDs {
		pageID := strings.TrimSpace(rawID)
		if pageID == "" {
			continue
		}
		blocks, err := f.fetchBlockTree(ctx, notionapi.BlockID(pageID))
		if err != nil {
			return nil, eris.Wrapf(err, "notion: fetch block children %s", pageID)
		}
		out = append(out, Page{
			ID:   pageID,
			Text: RenderBlocks(blocks),
		})
	}
	return out, nil
}

func (f *APIClientFetcher) fetchBlockTree(ctx context.Context, parentID notionapi.BlockID) ([]notionapi.Block, error) {
	children, err := f.fetchBlockChildren(ctx, parentID)
	if err != nil {
		return nil, err
	}

	blocks := make([]notionapi.Block, 0, len(children))
	for _, block := range children {
		blocks = append(blocks, block)
		if block == nil || !isImportedBlockType(block.GetType()) || !block.GetHasChildren() {
			continue
		}
		descendants, err := f.fetchBlockTree(ctx, block.GetID())
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, descendants...)
	}
	return blocks, nil
}

func (f *APIClientFetcher) fetchBlockChildren(ctx context.Context, blockID notionapi.BlockID) ([]notionapi.Block, error) {
	var all []notionapi.Block
	var cursor notionapi.Cursor
	for {
		resp, err := f.blocks.GetChildren(ctx, blockID, &notionapi.Pagination{
			StartCursor: cursor,
			PageSize:    100,
		})
		if err != nil {
			return nil, eris.Wrapf(err, "notion: get block children (block_id=%s, cursor=%q)", blockID, cursor)
		}
		all = append(all, resp.Results...)
		if !resp.HasMore {
			return all, nil
		}
		cursor = notionapi.Cursor(resp.NextCursor)
	}
}
