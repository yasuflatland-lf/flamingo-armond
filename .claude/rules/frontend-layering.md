---
paths: ["frontend/**"]
---

# Frontend layering

- Never import `src/app` from components, features, hooks, lib or schemas, including their tests.
- Keep single-segment modules in the consuming route. Move modules shared across segments or used by shared layers into `src/features/<entity>/`. Keep entity rules and hooks out of src/lib.
- Use cardgroups, cards, catalog, learn or profile. Import directly from `documents.ts`, `cache.ts` and `use-*.ts`. Avoid barrel exports.
