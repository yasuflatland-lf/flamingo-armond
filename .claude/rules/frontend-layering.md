---
paths: ["frontend/**"]
---

# Frontend layering

1. Place GraphQL documents, default variables, types derived from documents,
   Apollo cache helpers, and hooks in `src/features/<entity>/` when two or more
   top-level route segments (`src/app/<segment>/`) import them. The same rule
   applies when `src/components/`, `src/lib/`, or `src/hooks/` imports them.
2. Keep modules used by a single route segment in that segment. If another
   segment defines the module, move it to the consuming segment.
3. Feature modules must never import from `src/app/`. They may import from
   `@/generated`, `@/lib`, `@/components`, and other feature modules.
4. Use `documents.ts` for GraphQL documents, page-size constants, default
   variables, and types derived from documents. Use `cache.ts` for Apollo cache
   helpers and keep existing `use-*.ts` filenames for hooks. Import directly from
   these files and avoid `index.ts` barrels.
5. Use these feature entities: `cardgroups`, `cards`, `catalog`, `learn`, and `profile`.

## Enforced import edges

1. Files under `src/components/**`, `src/features/**`, `src/hooks/**`,
   `src/lib/**`, and `src/schemas/**`, including tests, must not import from
   `src/app/**`. `frontend/__tests__/**` and `src/app/**` are exempt. Other
   directions, such as `lib/` to `components/`, are not enforced by this rule.
2. The source of truth is the `lint/style/noRestrictedImports` override in
   [`frontend/biome.json`](../../frontend/biome.json). The `Biome check` step in
   [`frontend.yml`](../../.github/workflows/frontend.yml) enforces it in CI via
   `pnpm --filter frontend lint`.
3. `vi.mock("@/app/...")` string specifiers are not detected. This is harmless:
   the mock matters only when the subject imports that module, and that import
   is detected. To fix a violation, move the shared module into
   `src/features/<entity>/`.
