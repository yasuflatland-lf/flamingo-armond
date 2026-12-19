package usecase

import (
	"time"

	"backend/internal/domain"
)

type masterCardCandidate struct {
	Row  ParsedRow
	Card *domain.MasterCard
}

// masterRowSkip records one parsed row that domain.NewMasterCard rejected,
// carrying both the caller-facing diagnostic and the log-facing detail.
// The plan deliberately does not log: it stays pure, and the sync emits the
// structured warns from these entries.
type masterRowSkip struct {
	Position   int
	Reason     error
	Diagnostic CardImportError
}

// notionSyncPlan is everything a Notion sync would persist, computed without a
// repository, transaction runner, clock or logger. Keeping it a plain value —
// rather than wiring these steps into the sync routine — is what turns "never
// persist a plan that keeps nothing" into a checkable property of that value
// (NothingValidToPersist) instead of an ad-hoc condition.
type notionSyncPlan struct {
	Rows         []ParsedRow // Last valid row per front, in document order.
	ParseErrors  []CardImportError
	Cards        []*domain.MasterCard
	KeepFronts   map[string]struct{}
	DomainSkips  []masterRowSkip
	SkippedPages int
}

// NothingValidToPersist reports whether all parsed rows failed domain
// construction. Such a plan has an empty KeepFronts, so persisting
// it would let the diff-prune wipe a published deck. A plan with no rows at all
// deliberately does not qualify: the empty payload is caught earlier by the
// grammar-skip short-circuit.
func (p notionSyncPlan) NothingValidToPersist() bool {
	return len(p.Cards) == 0 && len(p.DomainSkips) > 0
}

// PruneSafe reports whether the diff-prune may run. Both oversize pages and
// pages that parse to zero cards count as skipped. A skipped page leaves the
// keep-set incomplete, so deletion is deferred until the next fully-parsed sync.
func (p notionSyncPlan) PruneSafe() bool { return p.SkippedPages == 0 }

// computeSyncPlan validates all parsed rows before deduplication so an invalid
// duplicate cannot displace a valid card. Winners retain their input positions.
func computeSyncPlan(
	rows []ParsedRow,
	parseErrs []CardImportError,
	skippedPages int,
	masterCardgroupID string,
	now time.Time,
) notionSyncPlan {
	candidates, skips := masterCardsFromParsedRows(masterCardgroupID, rows, now)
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
		Rows:         dedupedRows,
		ParseErrors:  append(parseErrs, dupErrs...),
		Cards:        cards,
		KeepFronts:   keepFronts,
		DomainSkips:  skips,
		SkippedPages: skippedPages,
	}
}

// masterCardsFromParsedRows validates every row, including duplicates, and pairs
// each valid row with a card positioned by its input index. A row the constructor
// rejects is skipped rather than failing the whole sync; the returned skips
// carry the caller diagnostic and the detail the warn is keyed on. See
// docs/backend/error-wrapping/log-structured-event-when-batch-item-fails.md.
func masterCardsFromParsedRows(
	masterCardgroupID string, rows []ParsedRow, now time.Time,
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
