# Backend authentication

> JWT verification (Supabase + Google OAuth), JWKS lifecycle, Echo middleware layering, role-based authorization. See `docs/backend.md` for runtime, `docs/backend-graphql.md` for resolver patterns, and `.claude/rules/error-wrapping.md` for the eris convention.

## Authentication

The backend uses an opt-in JWT verification model. Routes are divided into two groups:

```
GET  /            open (no auth)
GET  /health      open (no auth)
GET  /playground  open (no auth)
POST /query       AuthMiddleware → gqlgen handler
```

When an `Authorization` header is **absent**, the request passes through as anonymous — no `auth.AuthUser` is attached to the context. Resolvers themselves enforce identity per request via the usecase layer. When the header is **present and valid**, `auth.UserFrom(ctx)` returns the verified `*auth.AuthUser` (`Sub`, `Email`). When the header is **present but invalid**, the middleware short-circuits with HTTP 401 and sets `WWW-Authenticate: Bearer realm="api"`.

### Middleware layering

`e.Group("/query", authMW)` registers `AuthMiddleware` only on the `/query` route group. Playground, health, and the root handler live outside the group and are never touched by auth logic.

### Resolver usage

```go
func (r *queryResolver) Me(ctx context.Context) (*model.User, error) {
    u := auth.UserFrom(ctx)
    if u == nil {
        // anonymous — return guest data or error depending on the resolver's policy
        return nil, nil
    }
    // u.Sub and u.Email are available here
    _ = u.Sub
    return nil, nil
}
```

### 401 condition matrix

| Condition | Result |
|---|---|
| `Authorization` header absent | Anonymous passthrough (no 401) |
| Bearer token present, valid | 200 — `AuthUser` in context |
| Expired JWT (`exp` in past, outside 30 s leeway) | 401 |
| Tampered signature | 401 |
| Wrong `kid` (not in JWKS) | 401 |
| Missing or empty Bearer scheme | 401 |
| `alg=HS256` (confusion attack) | 401 |
| `alg=none` | 401 |
| Missing `exp` claim | 401 |
| Wrong `aud` | 401 |
| Wrong `iss` | 401 |

Accepted algorithms: ES256, RS256. A 30-second leeway is applied to `exp` to tolerate minor clock skew between services.

### WWW-Authenticate policy

All 401 responses carry `WWW-Authenticate: Bearer realm="api"`. The header deliberately omits `error` and `error_description` parameters (RFC 6750 §3.1) to minimize information disclosure — callers learn only that a valid Bearer token is required, not why verification failed.

### CSRF posture: bearer-only credential and CORS allowlist invariant

The API is structurally immune to CSRF because authentication never reads a credential the browser attaches automatically. This immunity is **implicit** — it rests on the *absence* of cookie auth and the *absence* of permissive CORS — so a future change can silently lose it. The following four properties are standing invariants; preserve all of them.

1. **Bearer-only credential.** The API authenticates **exclusively** via the `Authorization: Bearer <JWT>` header (`AuthMiddleware` in `backend/internal/auth/middleware.go`). The backend MUST NOT read any cookie, session, or other browser-auto-attached credential server-side. A header that the browser does not attach on its own for cross-origin requests is precisely what makes the API structurally CSRF-immune.
2. **Explicit CORS allowlist only.** No CORS middleware is configured, so the browser same-origin policy already blocks cross-origin custom-header requests. If CORS is ever added, it MUST use an explicit origin allowlist. Never combine `Access-Control-Allow-Origin: *` with credentials, and never reflect the request `Origin` header back into the response.
3. **Cookies break the immunity.** If any cookie-based credential is ever introduced, the CSRF immunity is lost. Explicit CSRF defenses then become mandatory: `SameSite=Lax|Strict` on the credential cookie plus either an anti-CSRF token or an `Origin` / `Sec-Fetch-Site` check on every state-changing route.
4. **JSON-only POST transport.** The GraphQL POST transport accepts only `application/json` (gqlgen `transport.POST` in `backend/cmd/server/main.go`). Do not register `transport.GET` or any form transport for mutation-capable operations — both are reachable cross-origin without a CORS preflight and would reopen the CSRF surface.

### JWKS lifecycle

`NewJWKSKeyfunc` wraps `MicahParks/keyfunc/v3` with `NoErrorReturnFirstHTTPReq: false`. This means:

- **Initial fetch is required** — if the JWKS endpoint is unreachable at startup, `ConfigFromEnv` / server startup fails immediately rather than silently caching nothing.
- **Periodic refresh failures are non-fatal** — the keyfunc library keeps the last successfully fetched key set in memory and continues verifying tokens. A transient JWKS outage does not bring down the server.

`NoErrorReturnFirstHTTPReq` defaults to **`true`** in `keyfunc/v3`, meaning the plain `keyfunc.NewDefaultCtx(ctx, urls)` constructor silently discards initial-fetch errors and returns a keyfunc that will verify nothing. To enforce fail-fast boot you must use `keyfunc.NewDefaultOverrideCtx` and pass an `Override{NoErrorReturnFirstHTTPReq: new(bool)}` (a pointer to `false`). The field name's polarity is the opposite of what "No error = good" suggests — treat it as "suppress-error flag" and always override it to `false`.

### Environment variables (auth)

See also the general env-vars table above.

| Variable | Required | Default | Purpose |
|---|---|---|---|
| `SUPABASE_JWKS_URL` | yes | — | JWKS endpoint URL (e.g. `https://<project>.supabase.co/auth/v1/.well-known/jwks.json`) |
| `SUPABASE_JWT_AUDIENCE` | yes | — | Expected `aud` claim value |
| `SUPABASE_JWT_ISSUER` | yes | — | Expected `iss` claim value |

The three `SUPABASE_JWT_*` variables are required. `ConfigFromEnv()` returns an error and the server fails to start if any is missing or empty — silent misconfiguration is not allowed.

### Authorization gates: object-level vs. field-level

A `@hasRole(ADMIN)`-style gate on a top-level query (e.g. `Query.users`) does **not** protect fields on the returned type that any other resolver might also expose. `User.roles` is reachable from `me`, the admin `users` connection and `adminUser`, every mutation payload that returns a `User`, and any future resolver that returns a `User` — the admin-only gate on `Query.users` covers exactly one of those entry points.

Only `User.roles` and `User.lastSignInAt` run `requireSelfOrAdmin` (`backend/graph/resolver/helpers.go`). `User.lastViewedCardgroup`, `User.learnDisplayMode` and `User.newCardRatio` resolve straight off `obj.ID` through the `UserPreference` loader with no caller check, so a resolver that returns a `User` other than the caller must gate itself or add field-level guards to those three fields first.

Field-level resolvers that expose privileged data must perform their own admin-or-self check inside the field resolver itself:

```go
func (r *userResolver) Roles(ctx context.Context, obj *model.User) ([]*model.Role, error) {
    loaders, gqlErr := loadersOrInternal(ctx)
    if gqlErr != nil {
        return nil, gqlErr
    }
    rolesThunk := loaders.RoleByUserID.Load(ctx, obj.ID)
    if gqlErr := requireSelfOrAdmin(ctx, loaders, obj.ID, "resolver: user roles: admin check"); gqlErr != nil {
        return nil, gqlErr
    }
    // ...
}
```

`requireSelfOrAdmin` (`backend/graph/resolver/helpers.go`) fetches the caller and delegates the access decision to `domain.CanViewPrivilegedUserField`. For a caller targeting another user, the helper loads the caller's roles through the `RoleByUserID` DataLoader, which batches the lookup with the page's other role loads. The helper returns `UNAUTHENTICATED` for a missing caller, `FORBIDDEN` when the domain denies access, or `CANCELLED`/`INTERNAL` for a loader error. The usecase layer decides admin-only business logic through `AdminChecker` / `AdminGate`. See [Inject `AdminChecker` for admin-exempt business logic](backend/library-gotchas/admin-checker-inject-for-admin-exempt-business-logic.md).

The "self or admin" check is the right granularity for fields where the owning user has a legitimate read interest in their own data. Use a dedicated admin check for a pure admin-only field because `requireSelfOrAdmin` grants access before loading roles when the domain finds an exact match between the caller and target IDs.

### Self-demotion guard

A user who is allowed to edit final role sets can remove their own admin role and lock the system out of admin operations. The usecase layer must reject "the caller is removing the admin role from themselves" before the DB write:

1. Compare `callerID` and `targetUserID` as uuid values (`sameUserID` in `backend/internal/usecase/admin_user.go`), not as strings: Postgres `uuid_in` resolves an upper-case, hyphen-less, braced or every-4-digit-hyphenated spelling to the same row, so a string compare lets a caller bypass the guard.
2. Resolve the submitted final `roleIds` to role names.
3. If the final set for the caller no longer contains the `"admin"` role, return the `CannotRevokeOwnAdminRoleError` union variant from `adminEditUser`.

This guard belongs in the usecase, not in the UI: the UI is one of N possible callers, and a CLI / API consumer / Apollo Studio request can hit the resolver directly. The role-name lookup is mandatory — comparing role IDs would couple the guard to seed data that varies between environments. The hardcoded `"admin"` matches `auth.Service.IsAdmin`'s same hardcoded literal; both move together when a second privileged role is introduced.

### Recheck the caller under the admin lock

Admin operations that can change admin membership or privileges must recheck the caller after acquiring the admin-role advisory lock. `AdminGate.Require` rejects unauthorized requests before validation. At the start of each `EditUser` and `DeleteUser` transaction, `requireAdminCallerTx` takes the lock and reads the caller's admin role again. If the caller lost that role, the operation returns `FORBIDDEN` without writing.

Every edit follows this order, including promotions, profile-only edits and self-edits. The admin lock precedes any `FOR UPDATE` lock on role rows.

### Bootstrap admin via `SUPER_USER_EMAILS`

A fresh deployment has zero admin rows, but every admin-management mutation is gated on `AdminGate.Require` and the `user_roles` RLS policy requires `is_admin(auth.uid())` — a chicken-and-egg deadlock. The backend never grants roles on its own. The first admin is written directly into `public.user_roles` by an operator-run seed task that reads `SUPER_USER_EMAILS`:

| Environment | Command | `SUPER_USER_EMAILS` is read from |
|---|---|---|
| Local | `make sync-env` (also runs on `make setup`) | `backend/.env.local` |
| Local, one address | `make seed-admin EMAIL=you@example.com` | not read; the `EMAIL` argument is used |
| Production | `make seed-admin-prod` (also runs inside `make setup-prod-postapply`) | root `.env`, exported to the shell by mise |

`make sync-env` seeds only while `backend/.env.local` starts with the `# managed-by: sync-env` marker line; for a user-owned file it skips the seed entirely, so use `make seed-admin EMAIL=you@example.com` instead.

Each task runs `INSERT INTO public.user_roles ... ON CONFLICT DO NOTHING` for every listed address that already has an `auth.users` row. It is idempotent and reports an address that has not signed in yet as a no-op, so sign in once and re-run. After the grant, sign out and back in (or wait for a token refresh) so the custom access token hook re-mints the JWT with `app_metadata.role = "admin"`.

`SUPER_USER_EMAILS` is an input to these seed tasks only; the backend server does not read it. Listing an address has no effect until a seed task runs, and removing one never revokes a role — demote through `adminEditUser`.

**Why there is no sign-in auto-promotion.** Supabase access tokens carry no top-level `email_verified` claim (only OIDC ID tokens do), and `user_metadata` is writable by the user, so the backend has no trustworthy per-request signal that the caller controls a listed address. The seed tasks run with operator authority instead.

### Detecting a deployment with no admin

On startup the backend counts `public.user_roles` rows that reference the `admin` role (`warnIfNoAdmin` in `backend/cmd/server/main.go`). When the count is zero it logs:

```
{"level":"WARN","msg":"admin bootstrap: no admin role-holder exists","admin_count":0}
```

Run the seed task for the environment from the table above. A failed count query logs `admin bootstrap: admin count check failed` with the eris `error_chain` and does not block startup.

### Manual SQL fallback (post-`make db-reset`)

`make db-reset` recreates the local Postgres database, so `auth.users` and every app table are dropped and every admin loses the role. The repo keeps no `supabase/migrations`; the app schema (including `public.roles` and an empty `public.user_roles`) returns only when the backend re-applies its migrations on boot. Restart the backend, sign in again with each listed account, then re-run `make sync-env`, or insert the row directly:

```bash
psql "$(supabase status -o env | grep '^DB_URL=' | cut -d= -f2- | tr -d '"')" <<'SQL'
INSERT INTO public.user_roles (user_id, role_id)
SELECT u.id, r.id
  FROM auth.users u, public.roles r
  WHERE u.email = 'you@example.com' AND r.name = 'admin'
ON CONFLICT DO NOTHING;
SQL
```

Or use the Make target wrapper:

```
make seed-admin EMAIL=you@example.com
```

The Make target runs the same `user_roles` INSERT, preceded by a `public.users` upsert, with host `psql` against the local Supabase `DB_URL`.

### Multi-layer security test coverage

Authorization rules implemented at the usecase level need tests at **both** the usecase layer and the resolver layer. Usecase tests confirm the rule (right sentinel returned, right error code mapped) but cannot catch wire-format regressions: an `extensions.code` typo, a resolver that swallows the usecase error and returns `nil`, or a gqlgen codec change that drops the `field` extension. Resolver-level wire tests built against `handler.NewServer` (see `docs/backend.md` § "Resolver-level wire tests") are the only layer that exercises the full request envelope. Apply this dual-layer rule to every guard whose failure mode is "user gains access they should not have" — privilege checks, owner checks, self-demotion, and role-mutation paths.

### Echo v5 + gqlgen error propagation

`echo.WrapHandler` (v5) converts a `http.Handler` into an `echo.HandlerFunc` that always returns `nil`. gqlgen's `handler.Server` is an `http.Handler`: it writes GraphQL errors into the response body as `{"errors":[...]}` with HTTP 200, and only ever writes a 5xx for catastrophic transport failures. Because `WrapHandler` returns `nil`, Echo's central error pipeline never sees these, which is fine: the GraphQL error is already transported in-band. Do **not** wrap gqlgen with a custom adapter that translates non-2xx into `echo.NewHTTPError` — that would cause a double write on the already-committed `ResponseWriter`.

### Custom access token hook

The Supabase Custom Access Token Hook (`public.custom_access_token_hook`) joins `public.user_roles` at JWT mint time and emits `app_metadata.role = "admin"` into the access token. The Next.js middleware (`frontend/src/lib/supabase/middleware.ts`) reads this via `supabase.auth.getClaims()` and forwards `isAdmin` as the `x-user-is-admin` request header; the root layout reads that header and passes `isAdmin` to `AppShell` without a GraphQL round-trip. See [`docs/backend/custom-access-token-hook.md`](backend/custom-access-token-hook.md) for the design decisions (join-at-mint vs sync-trigger, fail-closed on malformed events, stale-claim removal, canonical return shape, DROP-auto-revoke, operator precondition for the down migration). The consumer side is documented in [`docs/frontend/auth-supabase.md`](frontend/auth-supabase.md).
