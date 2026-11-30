# Defense-in-depth aggregate-method errors classify as INTERNAL, not BAD_USER_INPUT

> Part of the [error-wrapping conventions](../../../.claude/rules/error-wrapping.md) rules.

## Why

A field-validation sentinel can appear on two paths in the same usecase:

1. **Validation channel** (the user-input boundary): `domain.ParseX(in)` returns
   the sentinel because the user supplied a bad value. The usecase translates it
   via `liftValidationErr(translateXErr(err))` to `ucerr.NewValidationError(...)`,
   surfacing on the wire as `BAD_USER_INPUT` with the field name.
2. **Defense-in-depth path** (the aggregate behaviour method): `aggregate.UpdateX(parsedVO)`
   returns the same sentinel because the parsed VO turned out to be the zero value.
   By construction this is unreachable in production — `ParseX` upstream rejects
   the zero value first. If the path *does* fire, a programmer has bypassed the
   upstream gate.

The temptation is to route both paths through `translateXErr` "for consistency".
This is wrong: the two paths represent different failure modes and must classify
differently.

- **Validation channel** — the user gave bad input. The client receives
  `BAD_USER_INPUT` and the user can correct it.
- **Defense-in-depth path** — a programmer caller violated the aggregate's
  invariant after the gate. The client receives `INTERNAL` because the situation
  is a server-side bug, not a user-input problem. The Application layer logs the
  wrapped error chain so the bug can be diagnosed.

Collapsing both into `BAD_USER_INPUT` lies to the user: they cannot fix the input
because the input was already valid. Collapsing both into `INTERNAL` hides genuine
validation errors that the user could fix. The classification must match the
failure mode, not the sentinel identity.

## What

`stageCardText` parses the supplied text with `ParseCardText` and routes parser
errors through `translateCardErr`. For valid text it runs the callback supplied
by `stageCardFacePatch`. Both card aggregates expose the update methods
promoted from `CardFace`.

If `UpdateFront` or `UpdateBack` still rejects the parsed VO, a programmer
error has violated the invariant. `INTERNAL` is the honest classification
because surfacing the failure as `BAD_USER_INPUT` would mislead the client.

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

`wrapInfraErr` passes the zero-value sentinel to `eris.Wrap` with the
caller-supplied prefix. For `CardUsecase.Update`, the front update error is
wrapped as `usecase: card: update front`, following the canonical layer
prefix convention in [`.claude/rules/error-wrapping.md`](../../../.claude/rules/error-wrapping.md#error-wrapping-convention).

## How to recognise the pattern at review time

A defense-in-depth path is identifiable by three structural cues, **all of which
must hold**:

1. The aggregate method has a non-nil error signature returning the same sentinel
   as the upstream parser.
2. The usecase calls the parser first and the aggregate method second, on the same
   input.
3. The aggregate method's docstring explicitly describes itself as defense-in-depth
   (e.g. "The zero-value guard is defense-in-depth: production callers parse the
   input through `ParseX` before reaching this method").

If a method satisfies all three, its error path should classify as `INTERNAL` via
`eris.Wrap`. If only some hold (e.g. an aggregate method that takes a raw string
and is the *only* validation site), the aggregate-method path is the validation
channel and should route through the classifier.

## Comparison with the boundary-gate pattern

A related but distinct pattern is documented in
[`boundary-gate-replaces-domain-recheck.md`](../ddd-patterns/boundary-gate-replaces-domain-recheck.md):
when an invariant has a boundary gate, the aggregate's `Validate()` can drop the
re-check entirely. That pattern *removes* the redundant invariant. The
defense-in-depth pattern *keeps* the redundant invariant but classifies the
redundant path as `INTERNAL`.

The choice between them:

- **Drop the re-check** when the invariant has no defensive value (e.g.
  `Card.CardgroupID` is a user-input field gated at the boundary; an unreachable
  re-check has zero security weight).
- **Keep the re-check as defense-in-depth** when the invariant is an
  *aggregate-state* invariant the type enforces structurally (e.g. `Card.Front`
  must never be the zero `CardText`). A zero-value `Card.Front` corrupts the
  aggregate; the re-check stops the corruption from being committed even if the
  upstream parser is bypassed.

The two patterns are not in conflict — they apply to invariants of different
shapes.

## Reference

- `backend/internal/domain/card_face.go` defines the zero-value guards in
  `CardFace.UpdateFront` and `CardFace.UpdateBack`.
- `backend/internal/usecase/card_write_helpers.go` routes mutation errors
  through `wrapInfraErr` and parser errors through `translateCardErr`.
- Issue #213 — introduced this pattern for `Card.Front` / `Card.Back`.
- [`docs/backend/ddd-patterns/boundary-gate-replaces-domain-recheck.md`](../ddd-patterns/boundary-gate-replaces-domain-recheck.md) —
  the complementary pattern that drops the re-check.
- [`docs/backend/error-wrapping/application-presentation-error-responsibility.md`](application-presentation-error-responsibility.md) —
  the usecase is consumer-agnostic; the presentation layer maps errors to wire
  format. The classification choice belongs to the usecase, not the presentation
  layer.
