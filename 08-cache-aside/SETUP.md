# 08-cache-aside — Setup

## Project setup

### Certificates (local TLS)

```sh
mkcert -install
mkdir -p certs
mkcert -key-file certs/key.pem -cert-file certs/cert.pem localhost 127.0.0.1 ::1
```

### Backend (Go)

```sh
cd backend
go mod init cache-aside
go get github.com/jackc/pgx/v5/pgxpool
go get github.com/joho/godotenv
go get github.com/prometheus/client_golang/prometheus
go get golang.org/x/crypto/argon2
```

Module: `cache-aside` (Go 1.27). Direct dependencies: `pgx/v5`, `godotenv`, `client_golang`, `x/crypto`.

### Frontend (pnpm)

```sh
cd frontend
pnpm init

pnpm add -E react react-dom react-router
pnpm add -E zustand zod react-hook-form @hookform/resolvers
pnpm add -E @tanstack/react-table tanstack/react-query

pnpm add -D -E typescript vite @types/react @types/react-dom @vitejs/plugin-react
pnpm add -D -E tailwindcss @tailwindcss/vite oxlint
pnpm add -D -E vitest jsdom @testing-library/react @testing-library/user-event @testing-library/jest-dom

pnpm dlx shadcn@latest init -t vite

pnpm dlx shadcn@latest add form input button label
pnpm dlx shadcn@latest add table pagination
pnpm dlx shadcn@latest add dialog button-group

pnpm dlx shadcn@latest add checkbox calendar popover
pnpm dlx shadcn@latest add dropdown-menu combobox
pnpm dlx shadcn@latest add card field select

pnpm add -E papaparse xlsx
pnpm add -E -D @types/papaparse

pnpm add -D -E rollup-plugin-visualizer

pnpm dev
pnpm lint
```

### Dev tooling

- **Air**: `backend/.air.toml` + `backend/Containerfile.dev` (`air@v1.67.4`, watches `go/sql/mod/sum`, graceful SIGTERM).
- **Vite**: `/api` proxy target from `API_PROXY_TARGET`, `rollup-plugin-visualizer`, `vendor-react` chunk.
- **Vitest** (jsdom) · **oxlint**.

## API endpoints

Registered in `backend/internal/api/routes.go`. Errors via `httpx.WriteError` (single status-mapping point): `400` invalid, `401` unauthorized, `404` not found, `409` conflict, `500` internal; wrong method on a known path → `405`; bad path id → `400` "id must be a positive integer". JSON decoding rejects unknown fields and trailing data.

### Public

| Method | Route                | Description                                                           |
| ------ | -------------------- | --------------------------------------------------------------------- |
| GET    | `/metrics`           | Prometheus exposition; internal network only, never proxied by Nginx  |
| GET    | `/health`            | PostgreSQL ping → `200` `{"status":"ok",...}` / `503` down            |
| GET    | `/api/health`        | Same handler under `/api` (used by the frontend connectivity monitor) |
| POST   | `/api/auth/register` | `201` user + session cookie (register logs in); `409` duplicate email |
| POST   | `/api/auth/login`    | `200` user + cookie; `401` generic `invalid email or password`        |
| POST   | `/api/auth/logout`   | Deletes the server-side session, clears the cookie → `204`            |
| GET    | `/api/auth/me`       | Behind `RequireAuth`: `200` current user / `401`                      |

**Auth model:** argon2id PHC passwords; cookie carries an **opaque random token plus an HMAC signature** (`SESSION_SECRET`); PostgreSQL stores only the SHA-256, so a dump cannot be replayed as a session. Flags: `HttpOnly`, `SameSite=Lax`, `Path=/`, `Secure` when `SESSION_COOKIE_SECURE=true`, `MaxAge=SESSION_TTL`.

### Session-protected — catalog

| Method | Route                   | Description                                                                                                                                                                    |
| ------ | ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| GET    | `/api/products`         | List with items + cached `price` + derived `stock`; filters `?code=` (digits), `?name=`, `?like=` (max 20)                                                                     |
| POST   | `/api/products`         | One product (`name` + `items[]`) → `201` + `Location`; with `{"values":[{code?,name,items[]}]}` it is a bulk upsert → `200 {imported,updated,skipped}`; all-or-nothing: an invalid row → `400` `"row N: …"`, a name another product owns → `409`; `price`/`stock` are never accepted in a body |
| GET    | `/api/products/{id}`    | Detail → `200` / `400` / `404`                                                                                                                                                 |
| PATCH  | `/api/products/{id}`    | Name + items replaced wholesale (each line needs `unitId`); `price.RecalculateProducts` in the same tx; `price`/`stock` rejected as unknown fields                             |
| DELETE | `/api/products/{id}`    | `204`; `409` while referenced by sales                                                                                                                                         |
| GET    | `/api/ingredients`      | List with `stock`; `?name=`, `?like=` (max 20)                                                                                                                                 |
| POST   | `/api/ingredients`      | One ingredient → `201`; `unitId` must be the primary unit of its type; `409` duplicate name. With `{"values":[…]}` it is a bulk import (new ingredients and/or `presentations` for an existing `id`) → `200 {imported,skipped}` in one transaction |
| GET    | `/api/ingredients/{id}` | Detail → `200` / `404` / `400`                                                                                                                                                 |
| PATCH  | `/api/ingredients/{id}` | Partial (`name`, `stock`, `unitId`); `409` incompatible unit type                                                                                                              |
| DELETE | `/api/ingredients/{id}` | `204`; `409` while referenced by inventory, recipes or products                                                                                                                |
| GET    | `/api/inventory`        | Purchase presentations (one row per package sold by a supplier); `?like=` on ingredient name                                                                                   |
| POST   | `/api/inventory`        | `201`; validates price ≥ 0, package > 0, compatible unit type; recalculates recipe + product caches in-tx                                                                      |
| GET    | `/api/inventory/{id}`   | Detail → `200` / `404` / `400`                                                                                                                                                 |
| PATCH  | `/api/inventory/{id}`   | Partial; price/package/unit change recalculates affected caches in the same tx                                                                                                 |
| DELETE | `/api/inventory/{id}`   | `204` / `404`                                                                                                                                                                  |
| GET    | `/api/units`            | Catalog ordered by id (seeded by migration 003)                                                                                                                                |
| POST   | `/api/units`            | `201`; `409` duplicate abbreviation or second primary unit per type                                                                                                            |
| GET    | `/api/units/{id}`       | `200` / `404` / `400`                                                                                                                                                          |
| PATCH  | `/api/units/{id}`       | `409` cannot change the type of a unit in use; a `base_multiplier` change recalculates caches in-tx                                                                            |
| DELETE | `/api/units/{id}`       | `204`; `409` "unit is in use"                                                                                                                                                  |

### Session-protected — recipes & sales

| Method | Route                    | Description                                                                                                                                                                                        |
| ------ | ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| GET    | `/api/recipes`           | `?like=` (max 20) → `200`                                                                                                                                                                          |
| POST   | `/api/recipes`           | One recipe → `201` + `Location`; `409` duplicate name; `400` invalid refs, self-reference, **subrecipe cycle detected**. With `{"values":[…]}` it is a bulk import → `200 {imported,skipped}` in one transaction; subrecipe steps accept `subRecipeName` (existing or another batch row) |
| GET    | `/api/recipes/{id}`      | `200` / `404` / `400`                                                                                                                                                                              |
| PUT    | `/api/recipes/{id}`      | Full replace (PUT, not PATCH); recalculates ancestors + affected products in-tx                                                                                                                    |
| DELETE | `/api/recipes/{id}`      | `204`; recalculates parent recipes and product prices                                                                                                                                              |
| GET    | `/api/sales`             | `200 {items, count, total, reportedIds}` (`total` excludes reported sales). Params `limit` 1–100, `offset`, `from`/`to` (`YYYY-MM-DD`), `timeFrom`/`timeTo` (`HH:MM`), always in pairs             |
| POST   | `/api/sales`             | `201` + `Location`; server recomputes `total`; same tx inserts sale + items and **reserves stock** (`FOR UPDATE` in stable order); shortage → `409` "insufficient stock for X…" with full rollback |
| GET    | `/api/sales/export`      | Same filters, no pagination → `200 {sales, items}`                                                                                                                                                 |
| GET    | `/api/sales/{id}/items`  | Lines joined with products → `200` / `404`                                                                                                                                                         |
| POST   | `/api/sales/{id}/report` | `201`; `409` already reported                                                                                                                                                                      |
| GET    | `/api/sales/{id}/report` | `200` / `404`                                                                                                                                                                                      |
| DELETE | `/api/sales/{id}/report` | `204` / `404`                                                                                                                                                                                      |
| DELETE | `/api/sales/{id}`        | `204`; **releases the stock** the sale consumed (current catalog) in the same tx                                                                                                                   |

Not covered by `test.hurl`: `/api/recipes*` and `/metrics`.

## Environment

### `.env` (production)

```env
DB_USER=app
DB_PASSWORD=PasswordSecure123app
DB_NAME=app
PGDATA_VOLUME=learn-backend-08-pgdata
SESSION_SECRET=prod-only-change-me-not-a-real-secret
SESSION_TTL=168h
COMPOSE_PROFILES=prod
```

### `.env.dev` (development overlay)

Same keys with `DB_USER=fuis18`, `PGDATA_VOLUME=learn-backend-08-pgdata-dev` and a throwaway `SESSION_SECRET` (≥ 32 chars).
The dev stack must pass `--env-file .env.dev` explicitly. the host `go run .` auto-loads only `.env.dev`.
`.env.local` is git-ignored for real secrets.

Also set by Compose: `DB_HOST=postgres`, `DB_PORT=5432`, `DB_SSLMODE=disable`, `SESSION_COOKIE_SECURE=true` (prod only), `LOG_FORMAT=json`, `LOG_LEVEL=debug`, `CACHE_TTL` (default `30s`), dev `API_PROXY_TARGET=http://backend-dev:8080`.

## Frontend features

```
src/
├── app/            main.tsx, App.tsx, Router.tsx, index.css, App.css (grid layouts)
├── components/     Header, AlertDialog, ConnectionBanner, ErrorBoundary, ErrorState,
│                   ExportDialog, DetailsDialog, FormDialog, PaginationTable + ui/ (17 shadcn)
├── features/       auth, ingredients, inventory, products, recipes, registry, sales, units
│                   (each: api/ components/ hooks/ types/ utils/ index.ts)
├── hooks/          useAlert, usePagination
├── lib/            api.ts (apiFetch + events), errors.ts, date.ts, health.ts,
│                   importFile.ts (dynamic papaparse/xlsx), saveFile.ts
├── store/          themeStore, focusPreferenceStore, connectivityStore (zustand)
└── config.ts       page limit 10, health intervals (30s/5s/30s), currency formatters
```

- **Routing** — `PublicOnly` (`/login`, `/register`) + `RequireAuth` → `/` Registry (POS), `/ingredients`, `/products`, `/recipes`, `/sales`. Inventory has no route: it lives inside the Ingredients screen; `features/units` is API-only.
- **Registry (POS)** — focusable cell grid, product code lookup/upsert, live total, `useSubmitRegistry` → `POST /api/sales`.
- **Recipes** — master/detail layout: sticky form (ingredients editor, steps editor with subrecipes, tags) + table.
- **New resources** — Ingredients (with embedded inventory dialog/table), Inventory presentations, Units catalog, Products as bundles (recipe or ingredient lines).
- **CSV/XLSX/ODS** — shared `importFile.ts`/`saveFile.ts`; per-feature exports (ingredients+inventory, products+items, recipes+steps+ingredients, sales+details) as CSV pair or multi-sheet workbook; import dialogs for catalog/products/recipes (`.xlsx`/`.xls`/`.ods`).
- **Connectivity** — `ConnectionBanner` + `connectivityStore` polling `/api/health` with deduped in-flight checks.
- **Responsive** — Tailwind breakpoints only (no `@media`): viewport meta, `hidden sm:*` header labels, full-width dialogs on mobile, `overflow-x-auto` table wrapper, CSS-grid row layouts in `App.css`.
- **Testing** — Vitest + Testing Library.

## SQL tables

Migrations embedded, applied alphabetically (`001`–`011`, no gaps), one transaction per file, tracked in `schema_migrations(version, applied_at)`.

### `001_create_users.sql`

`id` (`BIGINT IDENTITY` PK), `username`, `email`, `password_hash`, `created_at`; unique index `users_email_lower_key ON (lower(email))`.

### `002_create_sessions.sql`

`token_hash` (`BYTEA` PK — SHA-256 of the cookie token), `user_id` (FK → `users` CASCADE), `created_at`, `expires_at`; indexes on `(user_id)` and `(expires_at)`.

### `003_create_units.sql` (+ seed)

`id` (PK), `name`, `abbreviation` (`UNIQUE`), `base_multiplier` (`NUMERIC(16,6) CHECK > 0`), `unit_type` (`CHECK IN ('MASS','VOLUME','UNITS','OTHER')`), `is_primary`; partial unique `units_primary_per_type_key ON (unit_type) WHERE is_primary`. Seeds 34 units — Gram (MASS), Milliliter (VOLUME) and Unit (UNITS) are primary.

### `004_create_ingredients.sql`

`id` (PK), `name` (unique ci), `stock` (`NUMERIC(12,4) CHECK >= 0`), `unit_id` (FK → `units` RESTRICT); index on `unit_id`.

### `005_create_inventory.sql` (+ view)

`id`, `ingredient_id` (FK RESTRICT), `package_quantity` (`NUMERIC(12,4) CHECK > 0`), `unit_id` (FK), `price` (`NUMERIC(12,2) CHECK >= 0`); indexes on `ingredient_id`, `unit_id`.

**View `ingredient_unit_prices`** — cheapest price per base unit:

```sql
SELECT i.ingredient_id, u.unit_type,
       MIN(i.price / (i.package_quantity * u.base_multiplier)) AS price_per_base_unit
FROM inventory i JOIN units u ON u.id = i.unit_id
WHERE i.package_quantity > 0 AND u.base_multiplier > 0
GROUP BY i.ingredient_id, u.unit_type;
```

### `006_create_recipes.sql` (3 tables)

- **`recipes`**: `id`, `name` (unique ci), `description`, `serving_size` (`CHECK > 0`), `level` (`CHECK IN ('Easy','Medium','Hard')`), `tags TEXT[]`, **`total_price`** (the cost cache, `CHECK >= 0`), `cost_updated_at`.
- **`recipe_ingredients`**: `recipe_id` (CASCADE), `ingredient_id` (RESTRICT), `unit_id` (RESTRICT), `quantity` (`CHECK > 0`), `notes`, `optional`, `position`; `UNIQUE (recipe_id, position)`.
- **`recipe_steps`**: `recipe_id` (CASCADE), `step_number` (`CHECK > 0`), `type` (`CHECK IN ('instruction','subrecipe')`), `instruction` (required for instruction rows), `sub_recipe_id` (FK `ON DELETE SET NULL`, no self-reference), `duration_min`, `notes`; `UNIQUE (recipe_id, step_number)`.

### `007_create_products.sql`

`id` (PK), `code` (`DEFAULT nextval('products_code_seq')`, `UNIQUE`), `name`, **`price`** (the price cache, `NUMERIC(12,2) CHECK >= 0`), **`stock`** (the stock cache, `INTEGER` — floored to whole bundles by the view, read-only in the API, written only by the triggers of `009`); index `products_name_idx ON (lower(name))`.

### `008_create_product_items.sql`

`id`, `product_id` (FK CASCADE), `line_type` (`CHECK IN ('recipe','ingredient')`), `recipe_id` / `ingredient_id` (exactly one set — `product_items_ref_check`), `quantity` (`NUMERIC(12,4) CHECK > 0` — portions for a recipe line, units of `unit_id` for an ingredient line), `unit_id` (`INTEGER NOT NULL`, FK → `units` — the unit the line is measured in), `position` (`CHECK >= 0`); `UNIQUE (product_id, position)`; indexes on the three FKs. There is deliberately **no `stock` column here**: product stock lives once, on `products`.

### `009_create_product_stock.sql` (view + triggers)

**View `product_stock`** — for every product, how many bundles the current ingredient stock allows: `MIN(ingredients.stock / need)` per consumed ingredient, `0` when no ingredient constrains it. Recipe lines are **portions** (`quantity / serving_size`), subrecipes are expanded recursively (path-array cycle guard) and every quantity converts through `units.base_multiplier` with a unit-type guard (a line whose unit type does not match the ingredient contributes nothing — same rule as the price cache). The result is **floored** with `FLOOR`: `products.stock` is `INTEGER`, so availability is whole bundles rounding down (a plain cast would round half away from zero — `12.5` would become `13`).

**Function `refresh_product_stock()`** + **6 statement-level triggers** on `ingredients`, `units`, `recipes`, `recipe_ingredients`, `recipe_steps` and `product_items`: each statement refreshes the affected products once (one `UPDATE` per statement, not per row). There is **no trigger on `products` itself** — the application writes `products` (code, name, price) without ever sending `stock`, so nothing can recurse.

### `010_create_sales.sql`

**`sales`**: `id` (`BIGINT IDENTITY` PK), `date`, `total` (`NUMERIC(12,2)`).

**`sales_items`**: `id` (`BIGINT IDENTITY`), `sale_id` (`BIGINT` FK CASCADE), `product_id` (`INTEGER` FK → `products`, **no `ON DELETE`** — blocks product deletion → `409`), `price_at_sale` (`NUMERIC(12,2) CHECK >= 0`), `quantity` (`INTEGER CHECK > 0`); `UNIQUE (sale_id, product_id)`.

### `011_create_sale_reports.sql`

`id`, `sale_id` (`UNIQUE` — one report per sale → duplicate is `409`, FK CASCADE), `reason`, `reported_at`.

Sequences: `products_code_seq`. Views: `ingredient_unit_prices`, `product_stock`.

## Core services

### `compose.yaml` (production)

Networks: `edge`, `internal`. Volumes: `pgdata` (named by `PGDATA_VOLUME`), `grafana_data`, `promdata`.

| Service      | Image / build                                           | Ports                | Notes                                                      |
| ------------ | ------------------------------------------------------- | -------------------- | ---------------------------------------------------------- |
| `nginx`      | root `Containerfile` (node build → `nginx:alpine-slim`) | `80:80`, `443:443`   | mounts `./certs` (ro); depends `anubis`                    |
| `anubis`     | `ghcr.io/techarohq/anubis:v1.28.2`                      | — (internal `:8923`) | `TARGET=http://nginx:8080`; depends `backend`              |
| `backend`    | `golang:1.27-alpine` build → `FROM scratch`             | — (internal 8080)    | healthcheck `/app/server -healthcheck`; depends `postgres` |
| `grafana`    | `grafana:13.3.0`                                        | `127.0.0.1:3000`     | provisioned datasource; dashboards in `grafana_data`       |
| `prometheus` | `prom/prometheus:v3.16.0`                               | `127.0.0.1:9090`     | 15 d retention, scrapes `backend:8080`                     |
| `postgres`   | `postgres:18-alpine`                                    | — (internal 5432)    | healthcheck `pg_isready`                                   |

### `compose.dev.yaml` (development overlay)

```sh
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml up
# with Prometheus + Grafana
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml --profile metrics up
```

| Service       | Image / build                             | Ports            | Volumes                                             |
| ------------- | ----------------------------------------- | ---------------- | --------------------------------------------------- |
| `frontend`    | `node:24-alpine` (`corepack && pnpm dev`) | `127.0.0.1:5173` | `./frontend:/app` + `frontend_node_modules`         |
| `backend-dev` | `Containerfile.dev` (Go + air)            | `127.0.0.1:8080` | `./backend:/app` + `go_mod_cache`, `go_build_cache` |

Profiles: `prod` runs `nginx`/`anubis`/`backend`, `dev` runs `frontend`/`backend-dev`, `metrics` runs `prometheus`/`grafana`. `postgres` has no profile and starts as a dependency. `backend-dev` has the network alias `backend` so `prometheus.yml` scrapes it in dev too.

The default profile comes from `COMPOSE_PROFILES` in the env file: `.env` sets `prod` (bare `podman-compose up` starts production), `.env.dev` sets `dev`. `metrics` is always opt-in with `--profile metrics`.

### Request flow

```
browser ─:443 TLS→ nginx ─┬─ /health → backend            (bypasses Anubis)
                          ├─ /api/   → backend            (direct)
                          └─ /       → Anubis → nginx :8080 (SPA + /api proxy) → backend
```

`/metrics` never crosses Nginx/Anubis — only Prometheus (internal network) scrapes it.

### The caches (in-process cache-aside + write-through invalidation)

Two layers, with different owners:

**1. In-process cache-aside** (`platform/cache`) — the read path memorizes results in the Go process: an in-process `map` with a **manual TTL** (`CACHE_TTL`, default `30s`) and **lazy expiration** (no background goroutine: an entry is checked when it is read and dropped on the spot when it is overdue). The pattern is the classic cache-aside one, owned by the service:

- **Read** — `Get` first; on a miss the repository hits the database and `Set` fills the entry for the next caller.
- **Write** — after a successful create/update/delete the service clears the affected catalogs, so the next read misses and repopulates instead of serving a stale value until the TTL expires.
- **Invalidation is catalog-wide** (not per key): a write changes rows the cached lists may contain and the set of affected list keys (every filter combination) is unknowable, so the whole catalog is dropped — correct and cheap at this scale. Cross-catalog invalidation goes through `cache.Invalidate(...)` (an inventory price feeds recipe costs and product prices, a unit multiplier feeds ingredient prices).
- Each catalog (`unit`, `ingredient`, `inventory`, `product`, `recipe`) registers two stores (whole lists and single rows) under one name; every lookup records `cache_hits_total` / `cache_misses_total` by `catalog`, so the hit ratio is one division away.

**2. Write-through denormalization** — the data itself lives precomputed in PostgreSQL, refreshed **as part of the write that stale them** — reads never aggregate:

| Package                 | Cached field          | Refreshed by                                                                                                                                                                                     |
| ----------------------- | --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `platform/cost`         | `recipes.total_price` | `RecalculateFromSeeds` — recursive walk of the subrecipe graph (`AffectedCTE`, path-array cycle guard), costs computed **from raw ingredients**                                                  |
| `platform/price`        | `products.price`      | `Recalculate` / `RecalculateProducts` — Σ over `product_items` using `recipes.total_price` and the `ingredient_unit_prices` view; runs inside the caller's transaction (`Querier` = `Exec` only) |
| _(the database itself)_ | `products.stock`      | view `product_stock` + `refresh_product_stock()` fired by 6 statement-level triggers (migration `009`) — refreshed even for writes that never go through the API                                 |

The two layers answer different questions: the in-process cache avoids re-running a read (it can serve a value at most `CACHE_TTL` old between invalidations), the write-through columns avoid re-aggregating at all (they are always current, because the write recomputes them).

Invalidation call sites for the two Go-maintained write-through caches (all inside the write transaction): recipe create/update/delete, inventory create/update/delete, product create/update/import/delete, unit `base_multiplier` change. Freshness stamp: `cost_updated_at` (`price_updated_at` no longer exists — the price row has no timestamp).

`platform/stock`: `Demand()` expands bundles recursively with **the same per-portion formula the `product_stock` view uses** (recipe lines are portions — `quantity / serving_size` — converted through `units.base_multiplier` with the same unit-type guard), `Reserve()`/`Release()` lock ingredient rows `ORDER BY id FOR UPDATE` (stable order → no deadlock); a shortage is `409` and the caller rolls back, so the column and the reservation can never disagree. Because the column is derived, `products.stock` is **read-only in the API**: it never appears in create/update/import bodies (the decoder rejects it as an unknown field).

### Observability

- **Prometheus** (`prometheus/prometheus.yml`): jobs `backend` → `backend:8080` and `prometheus` → `localhost:9090`, `scrape_interval 15s`.
- **Metrics** (`platform/metrics/metrics.go`, single declaration point): HTTP (RED) `http_requests_total`, `http_request_duration_seconds`, `http_requests_in_flight` labeled with `route` = `r.Pattern` (fallback `unmatched`); business counters (`products_created_total`, `sales_created_total`, `sale_total_amount`, `auth_*`, `ingredients/inventory/units/recipes_created_total`); cache counters `cache_hits_total` / `cache_misses_total` labeled with `catalog` (recorded by `platform/cache` itself, so a service never forgets to instrument a read path); custom `db_pool_connections` / `db_pool_max_connections` collector; `go_*` / `process_*`.

Useful PromQL:

```promql
sum by (route) (rate(http_requests_total[5m]))
sum(rate(http_requests_total{status=~"5.."}[5m])) / sum(rate(http_requests_total[5m]))
histogram_quantile(0.95, sum by (route, le) (rate(http_request_duration_seconds_bucket[5m])))
sum by (catalog) (rate(cache_hits_total[5m]))
sum(rate(cache_hits_total[5m])) / (sum(rate(cache_hits_total[5m])) + sum(rate(cache_misses_total[5m])))
increase(products_created_total[1h])
```

- **Grafana** (http://localhost:3000, admin/admin): datasource provisioned at `http://prometheus:9090`; bound to host loopback; dashboards live in the `grafana_data` volume (survive `down`, removed by `down -v`).

### Go packages (`backend/internal/`)

| Package                | Role                                                                                                                                 |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `api/`                 | composition root + all routes; chain `RequestID → Logger → Instrument → Recover → mux`                                               |
| `features/`            | vertical slices `auth, health, ingredient, inventory, product, recipe, sales, unit` (model → repository → service → handler + tests) |
| `platform/apperr/`     | error kinds → HTTP status                                                                                                            |
| `platform/cache/`      | cache-aside with manual TTL (`CACHE_TTL`), lazy expiry, write invalidation, hit/miss metrics                                        |
| `platform/cost         | price/`                                                                                                                              | the two write-through caches (see above) |
| `platform/stock/`      | stock reservation for sales                                                                                                          |
| `platform/db/`         | pgx pool, DSN, `.env.dev` loader, embedded migrations, PG error mapping (23505/23503), query tracer                                  |
| `platform/httpx/`      | `WriteJSON`, `ReadJSON` (`DisallowUnknownFields`), `PathID`, `WriteError`                                                            |
| `platform/logger/`     | `slog` from `LOG_FORMAT`/`LOG_LEVEL`, request-scoped logger in context                                                               |
| `platform/metrics/`    | Prometheus handler, `Instrument` RED middleware (must sit outside `Recover`), collectors                                             |
| `platform/middleware/` | `RequestID` → `Logger` → `Recover`                                                                                                   |

Layer rules: handlers never write SQL; services never touch `net/http`/pgx; validation order is part of the API contract (asserted by `test.hurl`); metrics/audit fire only after commit; `httpx.WriteError` is the only place that writes an error status.
