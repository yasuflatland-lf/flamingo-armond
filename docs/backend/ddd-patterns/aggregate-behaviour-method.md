# Aggregate behaviour methods: promoting anemic-domain logic

> Part of the [DDD patterns](./../../../.claude/rules/ddd-patterns.md) rules.

## Why

An "anemic domain" puts all logic in usecases: the domain model is a data carrier
(structs with no methods), and every caller reimplements the same invariant. The
costs:

- **Duplication.** An invariant checked in three usecases is three places to break
  independently.
- **Coupling.** Callers accumulate knowledge of internal domain rules they should not
  need to understand.
- **Testability.** Unit tests for the invariant live in the usecase test file instead
  of in a focused domain test.

Behaviour methods let the type enforce its own invariants and expose the validated
state via a single API surface.

## What (three promotions in issue #182)

### `Role.IsSystem()` (issue #182 item #14, #15)

Before: `usecase/admin_role.go` contained a local `isSystemRole(name string) bool`
check comparing the string against hardcoded `"admin"` and `"general"` literals.

After: `domain/role.go` owns the set and the method:

```go
var systemRoleNames = map[RoleName]struct{}{
    AdminRoleName:   {},
    GeneralRoleName: {},
}

func (r Role) IsSystem() bool {
    _, ok := systemRoleNames[r.Name]
    return ok
}
```

`Role.Rename` checks `IsSystem()` before assigning the parsed name. For a system
role it returns `ErrSystemRoleImmutable` and preserves the current name.
`Role.CanDelete` returns `!r.IsSystem()`. The admin role usecase calls these
methods to decide whether to persist the rename or delete the role.

### `Rating.IsValid()` (issue #182 item #16)

Before: rating bounds were checked inline in the swipe usecase via an ad-hoc range
comparison.

After: `domain/rating.go` owns the boundary:

```go
func (r Rating) IsValid() bool {
    return r >= RatingAgain && r <= RatingEasy
}
```

`RatingFromSwipe` is the sole validation entry point for raw swipe ratings,
accepting Again (1), Hard (2), and Easy (4). `Rating.IsValid()` checks the full
FSRS range (1–4) for the scheduler and repository reconstitution. The scheduler
panics on a rating outside that range because it indicates a programming error.

### `UserCardFSRS.ApplyRating()` (issue #182 item #18)

Before: `usecase/swipe.go` built a `UserCardFSRS{...}` struct literal and called
`scheduler.Apply` inline, producing a partial aggregate state that could diverge
from the constructor invariants if any field was missed.

After: the aggregate owns the state-transition logic:

```go
func (u *UserCardFSRS) ApplyRating(scheduler FSRSScheduler, rating Rating, now time.Time) {
    u.State = scheduler.Apply(u.State, rating, now)
}
```

The usecase passes the concrete scheduler and the rating parsed by
`RatingFromSwipe`. The aggregate updates its own state through the scheduler.

#### The scheduler clamps a backward-reading clock

`ApplyRating` hands `now` to the scheduler unchanged, and the scheduler clamps it:
`service.FSRSScheduler.Apply` raises `now` to `state.LastReview` whenever the
incoming timestamp reads earlier than the stored last review. The guard is the
`if now.Before(state.LastReview)` block at the top of `Apply` in
[`backend/internal/domain/service/fsrs_scheduler.go`](../../../backend/internal/domain/service/fsrs_scheduler.go).

The clamp is a domain safety rule, not an implementation convenience. A backward
clock step — an NTP correction, cross-instance skew — leaves `LastReview` after
`now`, which go-fsrs rejects as an invalid card (`validate.go`). `Apply` panics on
that error rather than widening its single-value signature, so one skewed request
would surface as an INTERNAL GraphQL error instead of a review. Clamping keeps elapsed time
non-negative, at the cost of treating a backward-skewed review as if it happened
at the instant of the previous one. Any reimplementation of the `ApplyRating`
path must reproduce it.

**A clamped apply cannot skew `user_card_fsrs.updated_at`.** The aggregate
carries no `UpdatedAt` field: `updated_at` is database-owned, and the
`trg_user_card_fsrs_set_updated_at` BEFORE INSERT OR UPDATE trigger assigns
`now()` on either upsert branch, so the persisted value is the database clock,
never the request's `now`. No request path reads it back; the queue predicates
compare `last_review` and `due` against learn-day boundaries, never against
`updated_at`. It stays as an audit column that the `cmd/seed` dump selects.

### Single-field aggregate mutation (`Cardgroup.Rename`, `CardFace.UpdateFront`/`UpdateBack`) (issues #212, #213)

**Before**: `CardgroupUsecase.Update` and `CardUsecase.Update` mutated the
persistence patch directly from a parsed VO:

```go
// old shape — patch derived from the local VO, aggregate never mutated
nameStr := name.String()
updated, err := u.repo.Update(ctx, id, repository.CardgroupUpdate{Name: &nameStr})
```

The aggregate (`*domain.Cardgroup`, `*domain.Card`) was loaded via `repo.FindByID`
but never mutated through a behaviour method. A future invariant spanning two
fields — say, `UpdatedAt >= CreatedAt` — would have had no obvious home.

**After**: each aggregate exposes a behaviour method that enforces the
aggregate-state invariant (the field must never become the zero VO). The usecase
mutates `existing` via the method, then derives the persistence patch from the
*mutated aggregate* for a rename and from the same parsed value written to the
aggregate for a card-face edit.

```go
// Cardgroup.Rename — usecase route-through
if err := existing.Rename(name); err != nil {
    return UpdateCardgroupOutcome{}, wrapInfraErr(err, "usecase: cardgroup: rename")
}
nameStr := existing.Name.String()
updated, err := u.repo.Update(ctx, id, repository.CardgroupUpdate{Name: &nameStr})
```

`Card` and `MasterCard` get `UpdateFront` and `UpdateBack` by embedding `CardFace`.

```go
// backend/internal/usecase/card_write_helpers.go, stageCardFacePatch excerpt
frontPatch, info, err = stageCardText(front, domain.ErrCardFrontRequired, domain.ErrCardFrontTooLong,
    func(text domain.CardText) (string, error) {
        if err := target.UpdateFront(text); err != nil {
            return "", wrapInfraErr(err, wrapPrefix+": update front")
        }
        return text.String(), nil
    })
```

The two-step "behaviour method → patch derivation" decouples invariant enforcement
from persistence shape; the repository patch DTO never knows about aggregate methods.

**Single-field vs combined method.** For per-field mutation — where the patch DTO
has a `*string` per field that may independently be `nil` — two single-field methods
beat one combined `UpdateText(front, back *CardText)` method. Reasons:

1. The patch's `nil = no change` semantics belong to the usecase layer; the
   aggregate should not interpret per-field nullability.
2. Each single-field method encodes exactly one invariant; combined methods
   accumulate tri-state pointer handling that obscures the per-field invariant.
3. Symmetric methods (`UpdateFront` / `UpdateBack`) document parity and let unit
   tests use a single shape.

**Defense-in-depth zero-value guard.** Each method's body is structurally identical:

```go
func (f *CardFace) UpdateFront(front CardText) error {
    if front == "" {
        return ErrCardFrontRequired
    }
    f.Front = front
    return nil
}
```

The guard is defense-in-depth: production callers parse the input through
`ParseCardText` before reaching the method. The guard fires only if a future caller
bypasses the parser, which is a programmer error that classifies as `INTERNAL`, not
`BAD_USER_INPUT`. See
[`docs/backend/error-wrapping/defense-in-depth-classification-internal.md`](../error-wrapping/defense-in-depth-classification-internal.md).

`Cardgroup.Rename` follows the identical shape using `CardgroupName` and
`ErrCardgroupNameRequired`.

**`UpdatedAt` is intentionally not stamped by the aggregate methods.** Persistence
is the canonical source of the modification timestamp: each table's
`trg_<table>_set_updated_at` BEFORE INSERT OR UPDATE trigger assigns `now()`, and
the gorm row field is read-only (`->`). Stamping `c.UpdatedAt = time.Now()` inside
a behaviour method would couple the aggregate to a clock seam and introduce a
second source-of-truth for the timestamp. `UserCardFSRS.ApplyRating` above follows
the same rule more strictly: its aggregate carries no `UpdatedAt` field at all.
