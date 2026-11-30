// master_catalog_import.go holds the learner catalog operations and their outcomes.
// Import, merge, and preview merge use withPublishedMaster in published_master_gate.go.
// Seeding default starters takes no caller-supplied ID. SeedForNewUser selects
// the starters within the published catalog.

package usecase

import (
	"context"
	"errors"

	"github.com/rotisserie/eris"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

// MergeMasterOutcome is the usecase result of MergeMaster. On the valid paths
// exactly one outcome is active: the happy path sets Cardgroup with the Added/Updated
// tallies and leaves NotFound false; the not-found path sets NotFound=true and leaves
// Cardgroup nil with zero tallies. Destination cardgroup auth failures are returned as
// errors, not via this outcome.
type MergeMasterOutcome struct {
	// Cardgroup is the caller-owned destination after the merge. Non-nil iff NotFound is false.
	Cardgroup *domain.Cardgroup
	// Added is the number of cards newly inserted into the destination.
	Added int64
	// Updated is the number of existing cards (same front) overwritten.
	Updated int64
	// NotFound reports a missing master and is true iff Cardgroup is nil. The XOR is a
	// producer contract, not a compile-time guarantee: a degenerate
	// {Cardgroup:nil, NotFound:false} result is treated as INTERNAL by the resolver's
	// defensive guard (newNoVariantSetError).
	NotFound bool
}

// PreviewMergeOutcome is the usecase result of PreviewMergeMaster. On the valid
// path Added/Updated carry the projected tally and NotFound is false; the not-found
// path sets NotFound=true with zero tallies. Destination auth failures are returned
// as errors, not via this outcome.
type PreviewMergeOutcome struct {
	Added    int64
	Updated  int64
	NotFound bool
}

// ImportMasterOutcome is the usecase result of ImportMaster. On the valid paths
// exactly one signal is set: Cardgroup on the happy path, NotFound=true when the
// master is missing from the catalog, or
// LimitReached when a non-admin caller already owns the maximum number of
// cardgroups. Both failure cases are surfaced
// as data (the MasterNotFoundError / CardgroupLimitReachedError union variants)
// rather than as errors so the resolver can return them in `data`. The XOR is a
// producer contract, not a compile-time guarantee: a degenerate
// {Cardgroup:nil, NotFound:false, LimitReached:nil} result is treated as INTERNAL
// by the resolver's defensive guard.
type ImportMasterOutcome struct {
	// Cardgroup is the newly created user-owned cardgroup snapshot on the happy
	// path. Non-nil iff neither NotFound nor LimitReached is set.
	Cardgroup *domain.Cardgroup
	// NotFound reports a missing master as determined by withPublishedMaster.
	NotFound bool
	// LimitReached is non-nil when the caller is a non-admin who already holds
	// domain.GeneralUserCardgroupLimit cardgroups. It carries the same cap/count
	// pair as CreateCardgroupOutcome.LimitReached so both entry points into "the
	// caller now owns a new deck" surface the quota identically.
	LimitReached *CardgroupLimitInfo
}

// ImportMaster creates a one-time snapshot with empty FSRS and swipe state.
// The copy transaction enforces the same cardgroup quota as Create. It locks
// the owner, checks the admin exemption, and counts owned cardgroups before
// the FOR SHARE re-read. A capped owner receives LimitReached.
// See withPublishedMaster for visibility, not-found, and authentication handling.
func (u *masterCatalogUsecase) ImportMaster(ctx context.Context, masterID string) (ImportMasterOutcome, error) {
	return withPublishedMaster(ctx, u.gate, masterID, "usecase: master catalog: import", "copy master to user",
		ImportMasterOutcome{NotFound: true}, func(ctx context.Context, caller domain.UserID) (ImportMasterOutcome, error) {
			res, err := u.deckUC.CopyMasterToUser(ctx, masterID, caller)
			if err != nil {
				return ImportMasterOutcome{}, err
			}
			return ImportMasterOutcome{Cardgroup: res.Cardgroup, LimitReached: res.LimitReached}, nil
		})
}

// MergeMaster merges a one-time snapshot into the destination. The delegate
// enforces ownership and returns an error for an unknown destination
// (BAD_USER_INPUT) or another owner's destination (UNAUTHENTICATED).
// See withPublishedMaster for visibility, not-found, and authentication handling.
func (u *masterCatalogUsecase) MergeMaster(ctx context.Context, masterID, cardgroupID string) (MergeMasterOutcome, error) {
	return withPublishedMaster(ctx, u.gate, masterID, "usecase: master catalog: merge", "merge master into cardgroup",
		MergeMasterOutcome{NotFound: true}, func(ctx context.Context, caller domain.UserID) (MergeMasterOutcome, error) {
			res, err := u.deckUC.MergeMasterIntoCardgroup(ctx, masterID, domain.CardgroupID(cardgroupID), caller)
			if err != nil {
				return MergeMasterOutcome{}, err
			}
			return MergeMasterOutcome{Cardgroup: res.Cardgroup, Added: res.Added, Updated: res.Updated}, nil
		})
}

// PreviewMergeMaster projects the merge counts without writing. The delegate
// returns the same destination ownership errors as MergeMaster.
// See withPublishedMaster for visibility, not-found, and authentication handling.
func (u *masterCatalogUsecase) PreviewMergeMaster(ctx context.Context, masterID, cardgroupID string) (PreviewMergeOutcome, error) {
	return withPublishedMaster(ctx, u.gate, masterID, "usecase: master catalog: preview merge", "preview merge into cardgroup",
		PreviewMergeOutcome{NotFound: true}, func(ctx context.Context, caller domain.UserID) (PreviewMergeOutcome, error) {
			res, err := u.deckUC.PreviewMergeMasterIntoCardgroup(ctx, masterID, domain.CardgroupID(cardgroupID), caller)
			if err != nil {
				return PreviewMergeOutcome{}, err
			}
			return PreviewMergeOutcome{Added: res.Added, Updated: res.Updated}, nil
		})
}

// SeedDefaultStarters copies the published, non-empty default-starter master
// decks into the authenticated caller's own cardgroups (idempotent — a no-op if
// the caller already owns a cardgroup). A starter that is published but holds
// zero cards is skipped by ListPublishedDefaultStartersTx, so a new user is never
// seeded with an empty deck. Unauthenticated callers receive ucerr.ErrUnauthenticated.
func (u *masterCatalogUsecase) SeedDefaultStarters(ctx context.Context) ([]*domain.Cardgroup, error) {
	caller := auth.UserFrom(ctx)
	if err := requireCallerSub(caller); err != nil {
		return nil, err
	}
	seeded, err := u.deckUC.SeedForNewUser(ctx, domain.UserID(caller.Sub))
	if err != nil {
		if isContextDone(err) {
			return nil, err
		}
		// Same deleted-account path as ImportMaster: the seed writes cardgroups
		// owned by the caller, so an unresolvable owner FK means the account is
		// gone and the client must sign out rather than page an operator.
		if errors.Is(err, repository.ErrCardgroupOwnerNotFound) {
			return nil, ucerr.ErrUnauthenticated
		}
		return nil, eris.Wrap(err, "usecase: master catalog: seed default starters")
	}
	return seeded, nil
}
