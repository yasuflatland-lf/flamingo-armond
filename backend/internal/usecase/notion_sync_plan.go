package usecase

import (
	"time"

	"backend/internal/domain"
)

type masterCardCandidate struct {
	Row  ParsedRow
	Card *domain.MasterCard
}

type masterRowSkip struct {
	Position   int
	Reason     error
	Diagnostic CardImportError
}

// A plain value lets us check for an empty keep-set before persistence.
type notionSyncPlan struct {
	Rows        []ParsedRow
	ParseErrors []CardImportError
	Cards       []*domain.MasterCard
	KeepFronts  map[string]struct{}
	DomainSkips []masterRowSkip
	KeptPages   []NotionKeptPage
}

func (p notionSyncPlan) NothingValidToPersist() bool {
	return len(p.Cards) == 0
}

func (p notionSyncPlan) PruneSafe() bool { return len(p.KeptPages) == 0 }

// Deduplicating before validation could let an invalid duplicate displace a valid card.
func computeSyncPlan(
	rows []ParsedRow,
	parseErrs []CardImportError,
	unreadable []NotionKeptPage,
	masterCardgroupID domain.MasterCardgroupID,
	now time.Time,
) notionSyncPlan {
	candidates, skips := masterCardsFromParsedRows(masterCardgroupID, rows, now)
	keptPages := append(unreadable, rejectedPages(rows, candidates)...)
	key := func(candidate masterCardCandidate) string { return candidate.Card.Front.MatchKey() }
	kept, dupErrs := dedupeByKey(candidates, key, notionDuplicateFrontDiagnostic)

	dedupedRows := make([]ParsedRow, len(kept))
	cards := make([]*domain.MasterCard, len(kept))
	keepFronts := make(map[string]struct{}, len(kept))
	for i, candidate := range kept {
		dedupedRows[i] = candidate.Row
		cards[i] = candidate.Card
		keepFronts[key(candidate)] = struct{}{}
	}
	return notionSyncPlan{
		Rows:        dedupedRows,
		ParseErrors: append(parseErrs, dupErrs...),
		Cards:       cards,
		KeepFronts:  keepFronts,
		DomainSkips: skips,
		KeptPages:   keptPages,
	}
}

func rejectedPages(rows []ParsedRow, candidates []masterCardCandidate) []NotionKeptPage {
	seen := make(map[string]bool)
	for _, candidate := range candidates {
		seen[candidate.Row.SourcePageID] = true
	}
	var rejected []NotionKeptPage
	for _, row := range rows {
		if !seen[row.SourcePageID] {
			rejected = append(rejected, NotionKeptPage{PageID: row.SourcePageID, Reason: NotionKeptPageAllRowsRejected})
			seen[row.SourcePageID] = true
		}
	}
	return rejected
}

func masterCardsFromParsedRows(
	masterCardgroupID domain.MasterCardgroupID, rows []ParsedRow, now time.Time,
) ([]masterCardCandidate, []masterRowSkip) {
	candidates := make([]masterCardCandidate, 0, len(rows))
	skipped := make([]masterRowSkip, 0)
	for i, row := range rows {
		card, err := domain.NewMasterCard(masterCardgroupID, row.Front, row.Back, i, now)
		if err != nil {
			skipped = append(skipped, masterRowSkip{
				Position: i,
				Reason:   err,
				Diagnostic: CardImportError{
					Line:    row.Line,
					Message: err.Error(),
					Kind:    CardImportErrKindHard,
					Front:   row.Front,
				},
			})
			continue
		}
		candidates = append(candidates, masterCardCandidate{Row: row, Card: card})
	}
	return candidates, skipped
}
