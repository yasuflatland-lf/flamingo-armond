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
`cardgroupUsecase` injects a role reader that can check the admin exemption on
the transaction that holds the per-owner cardgroup lock. The composition root
supplies `repository.UserRoleRepository`, which implements `HasRoleTx`.

```go
type AdminRoleTxReader interface {
    HasRoleTx(ctx context.Context, tx repository.Tx, userID string, roleName domain.RoleName) (bool, error)
}

func NewCardgroupUsecase(db repository.Tx, repo CardgroupRepository, roles AdminRoleTxReader) CardgroupUsecase {
    if roles == nil {
        panic("usecase: cardgroup: admin role reader is required")
    }
    return &cardgroupUsecase{repo: repo, roles: roles, tx: newTxRunner(db)}
}
```

`Create` authenticates the caller and validates the name before opening a
transaction. Inside that transaction, it runs these steps for every owner.

1. Call `lockCardgroupQuotaTx` to take the per-owner advisory lock with
   `AcquireUserCardgroupLockTx` and count the owner's cardgroups with `CountByOwnerTx`.
2. Read membership in `domain.AdminRoleName` with `HasRoleTx` on the same transaction.
3. If the owner is a non-admin at or above the cap, return `LimitReached`. Otherwise,
   insert with `CreateTx` while still holding the lock.

An `IsAdmin` read outside the transaction can observe admin membership that is
revoked before the owner lock is acquired. Under PostgreSQL's READ COMMITTED
isolation, the separate membership query after acquiring the lock sees
demotions committed before that query began. A demotion that commits after the
query can be ordered after that create because demotion does not read the
cardgroup count. The next create for the same owner waits for the owner lock
and reads membership in a new statement.

The resolver maps `LimitReached` to the `CardgroupLimitReachedError` GraphQL
union variant with `limit` and `current`. Demoted owners keep their existing
cardgroups, and the cap applies to subsequent creates.

## References

- [Result union "errors as data"](../error-wrapping/result-union-errors-as-data.md) — `CardgroupLimitReachedError` as the rejection union variant.
- [XOR-invariant outcome struct](xor-invariant-outcome-struct.md) — `CreateCardgroupOutcome` is a three-variant XOR (`Cardgroup` / `Validation` / `LimitReached`).
- [Consumer-defined narrow interface](consumer-defined-narrow-repo-interface.md) — `cardgroupQuotaTxRepo` is the helper-site narrow interface.
- [Pin unwrapped context error identity](../error-wrapping/pin-unwrapped-context-error-with-identity-check.md) — both infra calls in `lockCardgroupQuotaTx` (`AcquireUserCardgroupLockTx` and `CountByOwnerTx`) guard context errors via `wrapInfraErr` before wrapping.
- [AdminGate error classifier](../error-wrapping/error-classifier-helper-pass-through-with-caller-prefix.md) — the admin-required counterpart that returns `ForbiddenError` for non-admins.
