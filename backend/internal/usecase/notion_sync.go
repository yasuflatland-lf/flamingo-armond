package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/rotisserie/eris"

	"backend/internal/domain"
	"backend/internal/notion"
	"backend/internal/repository"
	"backend/internal/textdic"
)

var (
	ErrNotionSyncInvalidInput = errors.New("usecase: notion sync invalid input")
	ErrNotionSyncFetch        = errors.New("usecase: notion sync fetch failed")
	ErrNotionSyncParse        = errors.New("usecase: notion sync parse failed")
	ErrNotionSyncPersist      = errors.New("usecase: notion sync persist failed")
)

type NotionSyncMasterCardgroupRepository interface {
	LockAndFindByNameTx(ctx context.Context, tx repository.Tx, name domain.CardgroupName) (*domain.MasterCardgroup, error)
	CreateTx(ctx context.Context, tx repository.Tx, m *domain.MasterCardgroup) error
}

type NotionSyncMasterCardRepository interface {
	UpsertManyTx(ctx context.Context, tx repository.Tx, cards []*domain.MasterCard) (repository.UpsertManyTxResult, error)
	ListFrontsByMasterCardgroupTx(ctx context.Context, tx repository.Tx, masterCardgroupID domain.MasterCardgroupID) ([]string, error)
	DeleteByMasterCardgroupAndFrontsTx(ctx context.Context, tx repository.Tx, masterCardgroupID domain.MasterCardgroupID, fronts []string) (int64, error)
}

type MasterNotionSyncUsecase struct {
	clock               Clock
	fetcher             notion.Fetcher
	masterCardgroupRepo NotionSyncMasterCardgroupRepository
	masterCardRepo      NotionSyncMasterCardRepository
	tx                  repository.TxRunner
	logger              *slog.Logger
}

type SyncToMasterInput struct {
	PageIDs             []string
	MasterCardgroupName string
}

type ParsedRow struct {
	Front        string
	Back         string
	SourcePageID string
	Line         int
}

type NotionKeptPageReason string

const (
	NotionKeptPageOversize        NotionKeptPageReason = "OVERSIZE"
	NotionKeptPageNoCards         NotionKeptPageReason = "NO_CARDS"
	NotionKeptPageAllRowsRejected NotionKeptPageReason = "ALL_ROWS_REJECTED"
)

type NotionKeptPage struct {
	PageID string
	Reason NotionKeptPageReason
}

type MasterNotionSyncOutput struct {
	CardgroupID string
	Inserted    int64
	Updated     int64
	Deleted     int64
	Parsed      []ParsedRow
	ParseErrors []CardImportError
	KeptPages   []NotionKeptPage
}

func NewMasterNotionSyncUsecase(
	fetcher notion.Fetcher,
	masterCardgroupRepo NotionSyncMasterCardgroupRepository,
	masterCardRepo NotionSyncMasterCardRepository,
	tx repository.TxRunner,
	logger *slog.Logger,
) *MasterNotionSyncUsecase {
	if logger == nil {
		panic("usecase: notion sync: logger is required")
	}
	if fetcher == nil || masterCardgroupRepo == nil || masterCardRepo == nil {
		panic("usecase: notion sync: fetcher and master repositories are required")
	}
	return &MasterNotionSyncUsecase{
		tx:                  tx,
		clock:               systemClock{},
		fetcher:             fetcher,
		masterCardgroupRepo: masterCardgroupRepo,
		masterCardRepo:      masterCardRepo,
		logger:              logger,
	}
}

func (u *MasterNotionSyncUsecase) Sync(ctx context.Context, input SyncToMasterInput) (MasterNotionSyncOutput, error) {
	pageIDs := normalizePageIDs(input.PageIDs)
	if len(pageIDs) == 0 {
		return MasterNotionSyncOutput{}, eris.Wrap(ErrNotionSyncInvalidInput, "page ids are required")
	}
	cgName, cgNameErr := domain.ParseCardgroupName(input.MasterCardgroupName)
	if cgNameErr != nil {
		// Structured logs need the validation details omitted from the generic REST response.
		return MasterNotionSyncOutput{}, eris.Wrap(
			errors.Join(ErrNotionSyncInvalidInput, translateCardgroupNameErr(cgNameErr)),
			"cardgroup name is invalid",
		)
	}
	pages, err := u.fetcher.FetchPages(ctx, pageIDs)
	if err != nil {
		return MasterNotionSyncOutput{}, eris.Wrap(errors.Join(ErrNotionSyncFetch, err), "fetch pages")
	}

	rows, parseErrs, unreadable, err := parseNotionPages(pages)
	if err != nil {
		return MasterNotionSyncOutput{}, eris.Wrap(errors.Join(ErrNotionSyncParse, err), "parse pages")
	}
	if len(rows) == 0 {
		u.warnNoCards(ctx, len(unreadable))
		return MasterNotionSyncOutput{ParseErrors: parseErrs, KeptPages: unreadable}, nil
	}
	if len(rows) > cardImportParsedRowCap {
		return MasterNotionSyncOutput{}, eris.Wrap(ErrNotionSyncInvalidInput, "parsed rows exceed cap")
	}

	now := u.clock.Now().UTC()
	var plan notionSyncPlan
	var out MasterNotionSyncOutput
	err = runInTx(ctx, u.tx, func(tx repository.Tx) error {
		cardgroup, err := u.masterCardgroupRepo.LockAndFindByNameTx(ctx, tx, cgName)
		isNew := errors.Is(err, repository.ErrNotFound)
		if isNew {
			cardgroup, err = domain.NewDraftMasterCardgroup(cgName, now)
			if err != nil {
				return eris.Wrap(err, "build draft master cardgroup")
			}
		} else if err != nil {
			return eris.Wrap(err, "find master cardgroup")
		} else {
			out.CardgroupID = string(cardgroup.ID)
		}

		plan = computeSyncPlan(rows, parseErrs, unreadable, cardgroup.ID, now)
		// Logging here keeps computeSyncPlan testable without a fake logger.
		for _, skip := range plan.DomainSkips {
			u.warnSkippedMasterRow(ctx, cardgroup.ID, skip.Position, skip.Reason)
		}
		// Pruning with an empty keep-set would wipe the published deck.
		if plan.NothingValidToPersist() {
			return nil
		}
		if isNew {
			if err := u.masterCardgroupRepo.CreateTx(ctx, tx, cardgroup); err != nil {
				return eris.Wrap(err, "create master cardgroup")
			}
			out.CardgroupID = string(cardgroup.ID)
		}
		upserted, err := u.masterCardRepo.UpsertManyTx(ctx, tx, plan.Cards)
		if err != nil {
			return eris.Wrap(err, "upsert master cards")
		}
		out.Inserted = upserted.Inserted
		out.Updated = upserted.Updated
		// Stored cards lack source page IDs, so pruning cannot exclude individual pages.
		if !plan.PruneSafe() {
			return nil
		}
		currentFronts, err := u.masterCardRepo.ListFrontsByMasterCardgroupTx(ctx, tx, cardgroup.ID)
		if err != nil {
			return eris.Wrap(err, "list current fronts")
		}
		deleteFronts := frontsToDelete(currentFronts, plan.KeepFronts)
		deleted, err := u.masterCardRepo.DeleteByMasterCardgroupAndFrontsTx(ctx, tx, cardgroup.ID, deleteFronts)
		if err != nil {
			return eris.Wrap(err, "delete stale master cards")
		}
		out.Deleted = deleted
		return nil
	})
	if err != nil {
		return MasterNotionSyncOutput{}, eris.Wrap(errors.Join(ErrNotionSyncPersist, err), "persist master cards")
	}
	out.ParseErrors = plan.ParseErrors
	out.KeptPages = plan.KeptPages
	if plan.NothingValidToPersist() {
		u.warnNoCards(ctx, len(plan.KeptPages))
		return out, nil
	}
	out.Parsed = plan.Rows
	if !plan.PruneSafe() {
		for _, page := range plan.KeptPages {
			if page.Reason != NotionKeptPageNoCards {
				continue
			}
			out.ParseErrors = append(out.ParseErrors, zeroCardPageDiagnostic(page.PageID))
			u.logger.WarnContext(ctx, "notion sync: zero-card page kept",
				"cardgroup_id", out.CardgroupID,
				"page_id", page.PageID,
			)
		}
		out.ParseErrors = append(out.ParseErrors, CardImportError{
			Line:    0,
			Message: fmt.Sprintf("stale-card pruning deferred: %d page(s) skipped; deletion resumes on the next fully-parsed sync", len(plan.KeptPages)),
			Kind:    CardImportErrKindHard,
		})
		u.logger.WarnContext(ctx, "notion sync: stale-card prune deferred",
			"cardgroup_id", out.CardgroupID,
			"skipped_pages", len(plan.KeptPages),
		)
	}

	u.logger.InfoContext(ctx, "notion sync complete",
		"cardgroup_id", out.CardgroupID,
		"inserted", out.Inserted,
		"updated", out.Updated,
		"deleted", out.Deleted,
		"parse_errors_count", len(out.ParseErrors),
	)
	return out, nil
}

func (u *MasterNotionSyncUsecase) warnNoCards(ctx context.Context, count int) {
	u.logger.WarnContext(ctx, "notion sync: no card to persist, official cards kept", "kept_pages", count)
}

func normalizePageIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func parseNotionPages(pages []notion.Page) (
	rows []ParsedRow, errs []CardImportError, unreadable []NotionKeptPage, err error,
) {
	rows = make([]ParsedRow, 0, len(pages))
	errs = make([]CardImportError, 0, len(pages))
	for _, page := range pages {
		if v := validateImportPayloadSize(len(page.Text)); v != nil {
			errs = append(errs, CardImportError{Line: v.Line, Message: v.Message, Kind: CardImportErrKindHard})
			unreadable = append(unreadable, NotionKeptPage{PageID: page.ID, Reason: NotionKeptPageOversize})
			continue
		}
		words, parseErrs := textdic.Process(page.Text)
		if len(words) == 0 {
			unreadable = append(unreadable, NotionKeptPage{PageID: page.ID, Reason: NotionKeptPageNoCards})
		}
		for _, word := range words {
			rows = append(rows, ParsedRow{
				Front:        word.Front,
				Back:         word.Back,
				SourcePageID: page.ID,
				Line:         word.Line,
			})
		}
		for _, e := range parseErrs {
			kind, err := cardImportErrorKindFromSkipKind(e.Kind)
			if err != nil {
				return nil, nil, nil, err
			}
			errs = append(errs, CardImportError{
				Line:    e.Line,
				Message: e.Message,
				Kind:    kind,
				Snippet: e.Snippet,
			})
		}
	}
	return rows, errs, unreadable, nil
}

func zeroCardPageDiagnostic(pageID string) CardImportError {
	return CardImportError{
		Line:    0,
		Kind:    CardImportErrKindHard,
		Message: fmt.Sprintf("page %s produced no cards; its existing cards are kept until it parses again", pageID),
	}
}

// Across pages, "later occurrence" is the only stable way to identify the surviving row.
func notionDuplicateFrontDiagnostic(dropped, _ masterCardCandidate) CardImportError {
	return CardImportError{
		Line:    dropped.Row.Line,
		Message: "duplicate front in Notion pages (later occurrence wins)",
		Kind:    CardImportErrKindDuplicate,
		Front:   dropped.Row.Front,
		Back:    dropped.Row.Back,
	}
}

func (u *MasterNotionSyncUsecase) warnSkippedMasterRow(
	ctx context.Context, masterCardgroupID domain.MasterCardgroupID, position int, reason error,
) {
	u.logger.WarnContext(ctx, "notion sync: skipping invalid master card row",
		"cardgroupID", string(masterCardgroupID),
		"position", position,
		"field", masterRowErrorField(reason),
		"reason", reason.Error(),
	)
}

func masterRowErrorField(err error) string {
	switch {
	case errors.Is(err, domain.ErrCardFrontRequired), errors.Is(err, domain.ErrCardFrontTooLong), errors.Is(err, domain.ErrCardFrontInvalidCharacter):
		return "front"
	case errors.Is(err, domain.ErrCardBackRequired), errors.Is(err, domain.ErrCardBackTooLong), errors.Is(err, domain.ErrCardBackInvalidCharacter):
		return "back"
	default:
		return "id"
	}
}

func frontsToDelete(current []string, notionFronts map[string]struct{}) []string {
	// Case-sensitive matching could delete a card that the citext upsert matched under different casing.
	deleteFronts := make([]string, 0, len(current))
	for _, front := range current {
		if _, ok := notionFronts[domain.CardText(front).MatchKey()]; !ok {
			deleteFronts = append(deleteFronts, front)
		}
	}
	return deleteFronts
}
