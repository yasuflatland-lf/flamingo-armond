package notion

import (
	"strings"

	"github.com/jomei/notionapi"
)

func RenderBlocks(blocks []notionapi.Block) string {
	lines := renderBlockLines(blocks)
	return strings.Join(lines, "\n")
}

func renderBlockLines(blocks []notionapi.Block) []string {
	lines := make([]string, 0, len(blocks))
	for _, block := range blocks {
		if block == nil {
			continue
		}
		if text, ok := renderBlockText(block); ok {
			if trimmed := strings.TrimSpace(text); trimmed != "" {
				lines = append(lines, trimmed)
			}
		}
	}
	return lines
}

func renderBlockText(block notionapi.Block) (string, bool) {
	if !isImportedBlockType(block.GetType()) {
		return "", false
	}
	return block.GetRichTextString(), true
}

func isImportedBlockType(t notionapi.BlockType) bool {
	switch t {
	case notionapi.BlockTypeParagraph,
		notionapi.BlockTypeBulletedListItem,
		notionapi.BlockTypeNumberedListItem:
		return true
	default:
		return false
	}
}
