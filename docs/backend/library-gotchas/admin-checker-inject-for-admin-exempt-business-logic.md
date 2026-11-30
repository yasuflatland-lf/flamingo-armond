# Inject `AdminChecker` (bool) for admin-exempt business rules, not `AdminGate.Require`

> Part of the [Go library gotchas](../../../.claude/rules/go-library-gotchas.md) rules.

The backend has two distinct patterns for involving admin status in a usecase. Choosing
the wrong one produces either an overly restrictive gate or a missed exemption.

## The critical distinction: JWT database role vs. application role

The JWT carries a **Supabase/Postgres database role** claim (`authenticated`,
`anon`, `service_role`) that is distinct from the application-level
`admin` / `general` role stored in `public.user_roles`. `auth.AuthUser`
(`Sub`, `Email`) no longer surfaces a `Role` field — it was
removed (issue #832) because it was never the application role: reading it to
decide whether the caller is an admin silently compared two unrelated
concepts and always returned false for admin users. The application role is
determined by `auth.Service.IsAdmin(ctx, userID)`, which performs a database
membership check against `domain.AdminRoleName`.

## The two patterns and when to use each

### Admin-required gate: `AdminGate.Require`

Use this when **only admins may call the operation at all** (typically admin mutations).
`AdminGate.Require` confirms the bearer is an admin and returns their user ID; a
non-admin receives `ForbiddenError("admin only")` and the operation is not attempted.
See [`error-classifier-helper-pass-through-with-caller-prefix.md`](../error-wrapping/error-classifier-helper-pass-through-with-caller-prefix.md)
for the wrap convention.

### Admin-exempt rule: inject `AdminChecker` directly

When admins may bypass a restriction and the decision can be made outside a
transaction, inject `AdminChecker` and branch on `IsAdmin` inside the usecase.
`*auth.Service` satisfies `AdminChecker` in production, and tests substitute a
stub. The constructor panics when the injected checker is nil.

```go
// AdminChecker is the surface both AdminGate and direct admin-exempt callers use.
// Declared in usecase/admin_gate.go; *auth.Service satisfies it.
type AdminChecker interface {
    IsAdmin(ctx context.Context, userID string) (bool, error)
}
```

`userUsecase` holds an `auth AdminChecker` field and calls `IsAdmin` to
conditionally skip operations that apply only to non-admins.

## Worked example: per-user cardgroup creation cap

`domain.GeneralUserCardgroupLimit` caps non-admin owners at five cardgroups.
The create and import usecases inject `AdminRoleTxReader` so the exemption
check runs in the transaction that holds the per-owner cardgroup lock.
The composition root supplies the user-role repository to both constructors.

```go
type AdminRoleTxReader interface {
    HasRoleTx(ctx context.Context, tx repository.Tx, userID string, roleName domain.RoleName) (bool, error)
}
```

`Create` validates the name before opening its transaction. `ImportMaster`
checks catalog visibility before calling `CopyMasterToUser`, so an unknown
or draft master produces `NotFound` even for an owner at the cap.
Both write transactions call `admitNewCardgroupTx` before inserting a cardgroup.

1. Acquire the per-owner advisory lock with `AcquireUserCardgroupLockTx`.
2. Read membership in `domain.AdminRoleName` with `HasRoleTx` on the same transaction.
3. Count the owner's cardgroups with `CountByOwnerTx`, including for exempt owners.
4. Construct a `domain.CardgroupQuota` from the count and exemption.
   When `Reached()` is true, return `LimitReached` with the cap and current count.

Under PostgreSQL's READ COMMITTED isolation, the membership query sees
demotions committed while the transaction waited for the owner lock. A
demotion committed after that query can be ordered after the write because
demotion does not read the cardgroup count. The next create or import reads
membership again under the owner lock. Demoted owners retain any existing
cardgroups above the cap.

`SeedForNewUser` uses `lockAndCountOwnerCardgroupsTx` and returns early if the
owner already has a cardgroup. For an empty account it uses
`domain.NewCardgroupQuota(int64(count), false).Remaining()` to cap how many
starters it copies. Seeding applies the five-cardgroup cap to every owner
and skips the admin membership query.

The resolver maps `LimitReached` to the `CardgroupLimitReachedError` GraphQL
union variant with `limit` and `current`.

## References

- [Result union "errors as data"](../error-wrapping/result-union-errors-as-data.md) — `CardgroupLimitReachedError` as the rejection union variant.
- [XOR-invariant outcome struct](xor-invariant-outcome-struct.md) — `CreateCardgroupOutcome` is a three-variant XOR (`Cardgroup` / `Validation` / `LimitReached`).
- [Consumer-defined narrow interface](consumer-defined-narrow-repo-interface.md) — `cardgroupAdmissionRepo` exposes the lock and count operations.
- [Pin unwrapped context error identity](../error-wrapping/pin-unwrapped-context-error-with-identity-check.md) — `wrapInfraErr` preserves context error identity at every step of `admitNewCardgroupTx`.
- [AdminGate error classifier](../error-wrapping/error-classifier-helper-pass-through-with-caller-prefix.md) — the admin-required counterpart that returns `ForbiddenError` for non-admins.
