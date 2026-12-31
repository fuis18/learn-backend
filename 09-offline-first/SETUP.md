# 09-offline-first — Setup

## Project setup

### Certificates (local TLS)

```sh
mkcert -install
mkdir -p certs
mkcert -key-file certs/key.pem -cert-file certs/cert.pem localhost 127.0.0.1 ::1 admin.localhost
```

One certificate with both hostnames in the SAN (`localhost`, `admin.localhost`, `127.0.0.1`, `::1`). `*.localhost` resolves to `127.0.0.1` in modern browsers; if yours does not, add `127.0.0.1 admin.localhost` to `/etc/hosts`.

### Backend (Go)

```sh
cd backend
go mod init offline-first
go get github.com/jackc/pgx/v5/pgxpool
go get github.com/joho/godotenv
go get github.com/prometheus/client_golang/prometheus
go get golang.org/x/crypto/argon2
```

Module: `offline-first` (Go 1.27). Direct dependencies: `pgx/v5`, `godotenv`, `client_golang`, `x/crypto`.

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
pnpm dlx shadcn@latest add card field select accordion

pnpm add -E papaparse xlsx
pnpm add -E -D @types/papaparse

pnpm add -D -E rollup-plugin-visualizer

pnpm dev
pnpm lint
```

### Dev tooling

- **Air**: `backend/.air.toml` + `backend/Containerfile.dev` (graceful SIGTERM, watches `go/sql/mod/sum`).
- **Vite**: `allowedHosts: [".localhost"]` so `admin.localhost:5173` works, HMR pinned to `localhost`, `/api` proxy target from `API_PROXY_TARGET`.
- **Vitest** (jsdom) · **oxlint** · **rollup-plugin-visualizer** (bundle sizes).
- **Service worker build** — `pnpm build` runs `tsc -b && tsc -p tsconfig.sw.json && vite build && vite build --config vite.config.sw.ts`: the SW is bundled **last** so it can read the finished `dist/` (precache manifest + content-hash shell version, injected via `define`). `vite.config.sw.ts` uses `emptyOutDir: false` so it never wipes the app build.

## API endpoints

Registered in `backend/internal/api/routes.go`. Errors: `{"error": "..."}` via `apperr` (`400` invalid, `401` unauthorized, `404` not found, `409` conflict, `500` internal); wrong method on a known path → `405`. `RequireAuth` accepts only `Authorization: Bearer <access JWT>` — never the refresh cookie.

### Public

| Method | Route                | Description                                                                 |
| ------ | -------------------- | --------------------------------------------------------------------------- |
| GET    | `/health`            | PostgreSQL ping → `200` `{"status":"ok",...}` / `503` down                 |
| GET    | `/api/health`        | Same handler under `/api`                                                  |
| GET    | `/metrics`           | Prometheus exposition; internal network only                               |
| POST   | `/api/auth/register` | `201 {user, access_token, expires_in}` + `Set-Cookie refresh_token` (HttpOnly, Path=/api/auth) + JS-readable `session_hint`; `409` duplicate email |
| POST   | `/api/auth/login`    | `200` same body + cookies; `401` generic message (timing equalizer)        |
| POST   | `/api/auth/refresh`  | `200` new access token + **rotated** refresh cookie (old one invalidated atomically; reuse → `401` and both cookies cleared) |
| POST   | `/api/auth/logout`   | Deletes the server-side refresh token, clears both cookies → `204`         |
| GET    | `/api/auth/me`       | Current user → `200` / `401` (access JWT)                                  |

**Auth model:** access token = HS256 JWT (default 15 m) in memory only; refresh token = opaque random bytes HMAC-SHA256-signed, its SHA-256 stored in `refresh_tokens`; passwords = argon2id PHC. Cookies are host-only: `localhost` and `admin.localhost` keep independent sessions.

### Products (JWT)

| Method | Route                  | Description                                                                    |
| ------ | ---------------------- | ------------------------------------------------------------------------------ |
| GET    | `/api/products`        | List with `items` + cached `price` + derived `stock`. Filters `?code=` (digits), `?name=` (ci), `?like=` (ci, max 20) |
| POST   | `/api/products`        | `201` + `Location` for one product (`name` + `items[]`, each with required `unitId`); a body with top-level `values` is a bulk upsert `{"values":[{code?,name,items[]}]}` → `200 {imported,updated,skipped}`; all-or-nothing (`400 row N: …`); `price`/`stock` are never accepted |
| GET    | `/api/products/{id}`   | Detail with items → `200` / `400` / `404`                                      |
| PATCH  | `/api/products/{id}`   | Replaces name **and items** wholesale; recomputes the price cache; `stock` is still rejected in the body |
| DELETE | `/api/products/{id}`   | `204`; `409` "product has sales and cannot be deleted"                         |

### Ingredients & stock (JWT)

| Method | Route                              | Description                                                             |
| ------ | ---------------------------------- | ----------------------------------------------------------------------- |
| GET    | `/api/ingredients`                 | List with `stock`; `?like=` search                                      |
| POST   | `/api/ingredients`                 | `201`; `{name, unitId, stock?}` (`unitId` must be the primary unit of its type); a body with top-level `values` is a bulk import `{"values":[{name,unitId,stock?,presentations?} | {id,presentations?}]}` → `200 {imported,skipped}` |
| GET    | `/api/ingredients/{id}`            | Detail incl. `unit` and `unitCost` (cheapest offer per base unit)       |
| PATCH  | `/api/ingredients/{id}`            | Partial (`name`, `stock`, `unitId`)                                     |
| POST   | `/api/ingredients/{id}/stock`      | `200`; `{quantity, unitId?}` in any compatible unit, converted (2 kg → +2000 g) |
| DELETE | `/api/ingredients/{id}`            | `204`; `409` while referenced by inventory, a recipe or a product       |

### Inventory & quote (JWT)

| Method | Route                                     | Description                                                              |
| ------ | ----------------------------------------- | ------------------------------------------------------------------------ |
| GET    | `/api/inventory`                          | Purchase offers; `?like=` (ingredient name, max 20), `?supplierId=`      |
| POST   | `/api/inventory`                          | `201`; `{supplierId, ingredientId, packageQuantity, price, unitId?}`     |
| GET    | `/api/inventory/quote?ingredientId=&quantity=&unitId=` | `200 {ingredientId, needed, unit, candidates[]}` — each candidate: packages, amount, total, leftover, leftoverValue, **score = total + leftover value**, ascending, winner flagged `best` |
| GET    | `/api/inventory/{id}`                     | Detail with ingredient + supplier                                        |
| PATCH  | `/api/inventory/{id}`                     | Partial; a price/package/supplier change recalculates affected recipes and products in the same transaction |
| DELETE | `/api/inventory/{id}`                     | `204`                                                                   |

### Units (JWT)

`GET /api/units` · `POST /api/units` (`201`; `409` duplicate abbreviation or a second primary unit per type) · `GET /api/units/{id}` · `PATCH /api/units/{id}` (`409` cannot change the type of a unit in use) · `DELETE /api/units/{id}` (`409` unit is in use).

### Recipes (JWT)

`GET /api/recipes` · `POST /api/recipes` (`201` for one recipe; a body with top-level `values` is a bulk import `{"values":[{name,description,servingSize,level,tags,ingredients,steps}]}` with subrecipe steps by `subRecipeName` → `200 {imported,skipped}`) · `GET /api/recipes/{id}` · `PUT /api/recipes/{id}` (full update — PUT, not PATCH) · `DELETE /api/recipes/{id}`.

### Sales (JWT)

| Method | Route                     | Description                                                                       |
| ------ | ------------------------- | --------------------------------------------------------------------------------- |
| GET    | `/api/sales`              | `200 {items, count, total, reportedIds}` (`total` excludes reported sales). Params `limit` 1–100, `offset`, `from`/`to` (`YYYY-MM-DD`), `timeFrom`/`timeTo` (`HH:MM`), always in pairs |
| POST   | `/api/sales`              | `201`; server recomputes `total`; the same transaction **spends ingredient stock** recursively through subrecipes; shortage → `409` "insufficient stock for X: N available, M needed" (full rollback) |
| GET    | `/api/sales/export`       | Every sale + item matching the filter, no pagination                             |
| GET    | `/api/sales/{id}/items`   | Lines joined with products → `200` / `404`                                       |
| POST   | `/api/sales/{id}/report`  | `201`; `409` already reported                                                    |
| GET    | `/api/sales/{id}/report`  | `200` / `404`                                                                    |
| DELETE | `/api/sales/{id}/report`  | `204` / `404`                                                                    |
| DELETE | `/api/sales/{id}`         | `204`; cascades items + report **and returns the stock**                         |

### Admin — `admin.localhost` (JWT; any authenticated user for now, `RequireAdmin` planned)

| Method | Route                                  | Description                                                        |
| ------ | -------------------------------------- | ------------------------------------------------------------------ |
| GET    | `/api/admin/sale-reports`              | Review queue: reason + status (`pending` → `approved`), newest first |
| POST   | `/api/admin/sale-reports/{id}/approve` | `204`; `409` already approved                                       |
| DELETE | `/api/admin/sale-reports/{id}`         | `204` cancels the report (sale returns to totals)                   |
| GET    | `/api/admin/suppliers`                 | List ordered by id                                                  |
| POST   | `/api/admin/suppliers`                 | `201` + `Location` for one supplier (`{name, contact_email, phone?}`); a body with top-level `values` is a bulk import `{"values":[{name,contact_email,phone?,offers?} | {id,offers?}]}` → `200 {imported,skipped}` |
| GET    | `/api/admin/suppliers/{id}`            | Supplier + `itemCount` (packages it sells)                          |
| PATCH  | `/api/admin/suppliers/{id}`            | Full edit                                                           |
| DELETE | `/api/admin/suppliers/{id}`            | `204`; cascades its offers and recalculates affected recipes/products in the same transaction |

## Environment

### `.env` (production)

```env
DB_USER=app
DB_PASSWORD=PasswordSecure123app
DB_NAME=app
PGDATA_VOLUME=learn-backend-09-pgdata

JWT_ACCESS_SECRET=prod-only-change-me-jwt-access-not-a-real-secret
JWT_ACCESS_TTL=15m

REFRESH_SECRET=prod-only-change-me-refresh-not-a-real-secret-0123
REFRESH_TTL=168h

REFRESH_COOKIE_DOMAIN=
```

| Variable               | Value          | Description                                                                                   |
| ---------------------- | -------------- | --------------------------------------------------------------------------------------------- |
| `DB_USER` / `DB_PASSWORD` / `DB_NAME` | fixtures | PostgreSQL role/password/database → `POSTGRES_*` + backend DSN (fail-fast `${VAR:?...}`)       |
| `PGDATA_VOLUME`        | `learn-backend-09-pgdata` | Explicit volume name — prod and dev databases stay isolated                     |
| `JWT_ACCESS_SECRET`    | dev string     | HS256 key for access JWTs (≥ 32 chars); deliberately different from `REFRESH_SECRET`           |
| `JWT_ACCESS_TTL`       | `15m`          | Access token lifetime (default `15m`)                                                          |
| `REFRESH_SECRET`       | dev string     | HMAC-SHA256 key for the refresh-cookie signature (≥ 32 chars)                                  |
| `REFRESH_TTL`          | `168h`         | Refresh token/cookie lifetime (default 7 days)                                                 |
| `REFRESH_COOKIE_DOMAIN`| *(empty)*      | Host-only on purpose: `Domain=localhost` is dropped by browsers as a public suffix, so a shared session is impossible with these hostnames |

### `.env.dev` (development overlay)

Same keys with throwaway secrets, `DB_USER=fuis18`, `PGDATA_VOLUME=learn-backend-09-pgdata-dev`, and **`REFRESH_COOKIE_NAME=refresh_token_dev`** — a different cookie name so the prod and dev stacks (same hosts, cookies ignore ports) never overwrite each other's sessions.

**Rules:** the dev stack must pass `--env-file .env.dev` explicitly; the host `go run .` auto-loads only `.env.dev`; `.env.local` is git-ignored for real secrets.

Also set by Compose: `REFRESH_COOKIE_SECURE` (`true` prod / `false` dev), `CACHE_TTL` (default `30s`), `LOG_FORMAT=json`, `LOG_LEVEL=debug`, `DB_HOST=postgres`, `DB_PORT=5432`, `DB_SSLMODE=disable`, dev `API_PROXY_TARGET=http://backend-dev:8080`.

> Note: `frontend/.env.development` sets `VITE_SESSION_HINT_NAME=session_hint_dev`, but the backend always sets `session_hint` — the dev SPA's hint name is stale.

## Frontend features

```
src/
├── app/            main.tsx, Router.tsx (branches on hostname), App.tsx (main shell),
│                   AdminApp.tsx (admin shell), registerSw.ts (prod-only SW registration)
├── components/     Header, FormDialog, ExportDialog, DetailsDialog, AlertDialog,
│                   ErrorState, ErrorBoundary, PaginationTable, ConnectionBanner,
│                   StaleDataBanner + ui/ (18 shadcn)
├── features/       admin, auth, ingredients, inventory, products, recipes,
│                   registry, sale-reports, sales, suppliers, units
│                   (each: types/ api/ hooks/ components/ utils/ index.ts)
├── lib/            api.ts (silent refresh + offline choke point), session.ts,
│                   health.ts, errors.ts, offlineCache.ts (page ↔ SW contract),
│                   date.ts, saveFile.ts, importFile.ts
├── sw/             Service Worker: routes.ts (request classifier), strategies.ts
│                   (pure, unit-tested), sw.ts (entry; built by vite.config.sw.ts)
├── store/          themeStore, focusPreferenceStore, connectivityStore (zustand)
└── config.ts       page limit, health intervals, currency formatters
```

- **Routing** — `useIsAdminHost()` (`hostname.startsWith("admin.")`) picks `AdminApp` vs `App` from the **same SPA bundle** (one Nginx `server_name localhost admin.localhost`). Main nav: Registry `/`, Products, Recipes, Ingredients, Sales. Admin nav: Suppliers, Sale reports. Shared `/login` and `/register`.
- **Connectivity & silent refresh** — `connectivityStore` + `ConnectionBanner` (browser `online/offline`, `api:unreachable/reachable` events, 30 s heartbeat with exponential backoff, `invalidateQueries()` on recovery); `apiFetch` normalizes network failures and does **silent refresh** — on `401` it calls `/api/auth/refresh` once and replays the request; cross-tab refresh serialized with the **Web Locks API**; `session.ts` (`localStorage` `auth.session` + `session_hint` cookie) lets a logged-out page load make **zero requests**.
- **Offline reads (Service Worker + Cache API)** — hand-written SW in `src/sw/`, built as the last step of `pnpm build` into `dist/sw.js` and registered **only in production** (there is no `dist/sw.js` in dev). Navigations: network-first, precached `index.html` as offline fallback. Assets: cache-first (content-hashed names). `GET /api/*`: network-first with the saved `200` from the `api-data` cache as fallback, marked `X-API-Source: cache` → `api:response` → `StaleDataBanner` ("Showing saved data"). `api:reachable` fires only for network answers; `/api/health` is never cached (the heartbeat must stay truthful). `install` fills `shell-<hash>` from the injected precache manifest, `activate` drops older shells and keeps `api-data` across deploys; `api-data` is cleared on every login/logout/register because it is keyed by URL, not by user.
- **Offline writes (fail fast, one choke point)** — every mutation goes through `apiMutation()`; when `navigator.onLine === false` it rejects in 0 ms with `ApiError kind:"offline"` ("You're offline. This change was not sent.") without touching the network. `onLine` only negates — when it reports "online" the `fetch` is the source of truth. A network-failed bootstrap refresh does not declare the session dead: it continues to `/auth/me` (answered from the cache), and a `401` after it is flagged `unverified` so the guard shows its retry screen instead of bouncing to `/login`. **Pending (nivel 2):** an outbox in `IndexedDB` to queue offline mutations and replay them.
- **Token storage** — access JWT in an **in-memory zustand store only** (never `localStorage`); reloaded by a silent refresh using the HttpOnly cookie.
- **New screens** — Suppliers (admin, with per-supplier offers accordion + import/export), Sale reports (review queue with approve/cancel), Quote (`StockQuoteSection`: debounced `GET /api/inventory/quote`, ranked candidates, custom vs supplier choice), AddStockDialog (stock in any compatible unit with quote-assisted supplier pick).
- **Forms/tables/data** — `react-hook-form` + `zod`, `@tanstack/react-table`, `@tanstack/react-query`, CSV/XLSX/ODS via `papaparse`/`xlsx` (the admin data page imports and exports `.ods` workbooks as well).
- **Testing** — Vitest + Testing Library (jsdom).

## SQL tables

Migrations embedded, applied alphabetically, one transaction per file, tracked in `schema_migrations(version, applied_at)`.

### `001_create_users.sql`

`id` (`BIGINT IDENTITY` PK), `username`, `email`, `password_hash` (argon2id PHC), `created_at`; unique index `users_email_lower_key ON (lower(email))`.

### `002_create_refresh_tokens.sql`

| Column        | Type           | Notes                                                        |
| ------------- | -------------- | ------------------------------------------------------------ |
| `token_hash`  | `BYTEA`        | `PRIMARY KEY` — SHA-256 of the opaque refresh token           |
| `user_id`     | `BIGINT`       | `NOT NULL`, FK → `users(id)` `ON DELETE CASCADE`              |
| `rotated_from`| `BYTEA`        | Previous token (rotation chain)                               |
| `created_at`  | `TIMESTAMPTZ`  | `NOT NULL`, `DEFAULT NOW()`                                   |
| `expires_at`  | `TIMESTAMPTZ`  | `NOT NULL`                                                    |

Indexes on `(user_id)` and `(expires_at)`.

### `003_create_units.sql`

`id` (`SERIAL` PK), `name`, `abbreviation` (`UNIQUE`), `base_multiplier` (`NUMERIC(16,6) CHECK > 0`), `unit_type` (`CHECK IN ('MASS','VOLUME','UNITS','OTHER')`), `is_primary`; partial unique index `units_primary_per_type_key ON (unit_type) WHERE is_primary` — one base unit per type. Seeded with 35 units (Gram primary for MASS, Milliliter for VOLUME, Unit for UNITS…).

### `004_create_ingredients.sql`

`id` (PK), `name` (unique on `lower(name)`), `stock` (`NUMERIC(12,4) CHECK >= 0` — measured in the unit's primary unit), `unit_id` (FK → `units` `ON DELETE RESTRICT`).

### `005_create_suppliers.sql`

`id` (`BIGINT IDENTITY` PK), `name`, `contact_email`, `phone` (default `''`), `created_at`; index on `(created_at)`.

### `006_create_inventory.sql` (+ view)

`id` (PK), `ingredient_id` (FK → `ingredients` RESTRICT), `supplier_id` (FK → `suppliers` CASCADE), `package_quantity` (`CHECK > 0`), `unit_id` (FK → `units`), `price` (`NUMERIC(12,2) CHECK >= 0`); indexes on the three FKs.

**View `ingredient_unit_prices`** — cheapest price per base unit per ingredient and unit type:

```sql
SELECT i.ingredient_id, u.unit_type,
       MIN(i.price / (i.package_quantity * u.base_multiplier)) AS price_per_base_unit
FROM inventory i JOIN units u ON u.id = i.unit_id
WHERE i.package_quantity > 0 AND u.base_multiplier > 0
GROUP BY i.ingredient_id, u.unit_type;
```

### `007_create_recipes.sql` (3 tables)

- **`recipes`**: `id`, `name` (unique ci), `description`, `serving_size` (`CHECK > 0`), `level` (`CHECK IN ('Easy','Medium','Hard')`), `tags TEXT[]`, `total_price` (cached, `CHECK >= 0`), `cost_updated_at`.
- **`recipe_ingredients`**: `recipe_id` (FK CASCADE), `ingredient_id` (FK RESTRICT), `unit_id` (FK RESTRICT), `quantity` (`CHECK > 0`), `notes`, `optional`, `position`; `UNIQUE (recipe_id, position)`.
- **`recipe_steps`**: `recipe_id` (FK CASCADE), `step_number`, `type` (`CHECK IN ('instruction','subrecipe')`), `instruction`, `sub_recipe_id` (FK → `recipes` `ON DELETE SET NULL`, no self-reference), `duration_min`, `notes`; `UNIQUE (recipe_id, step_number)`.

### `008_create_products.sql`

`id` (PK), `code` (`DEFAULT nextval('products_code_seq')`, `UNIQUE`), `name`, `price` (`NUMERIC(12,2)` — **cached**, `CHECK >= 0`), `stock` (`INTEGER` — **derived**, maintained by triggers); index `products_name_idx ON (lower(name))`.

### `009_create_product_items.sql`

`id`, `product_id` (FK CASCADE), `line_type` (`CHECK IN ('ingredient','recipe')`), `recipe_id` / `ingredient_id` (exactly one set — `product_items_ref_check`), `unit_id` (FK → `units`, **required** — every line states the unit its quantity is measured in), `quantity` (`CHECK > 0`), `position`; `UNIQUE (product_id, position)`; indexes on `product_id`, `recipe_id` and `ingredient_id`.

### `010_create_sales.sql`

**`sales`**: `id` (`BIGINT IDENTITY` PK), `date` (`TIMESTAMP DEFAULT NOW()`), `total` (`NUMERIC(12,2)`).

**`sales_items`**: `id`, `sale_id` (FK CASCADE), `product_id` (`INTEGER`, FK → `products`), `price_at_sale` (`NUMERIC(12,2) CHECK >= 0`), `quantity` (`CHECK > 0`); `UNIQUE (sale_id, product_id)`.

### `011_create_sale_reports.sql`

`id`, `sale_id` (`UNIQUE`, FK CASCADE), `reason`, `status` (`CHECK IN ('pending','approved')`, default `pending`), `reported_at`.

### `012_create_product_stock.sql` (view + triggers)

**View `product_stock`** — derived stock of each product: `FLOOR` of the minimum over its ingredients of `stock / demand`, expanding recipe lines, subrecipes and unit conversions the same way `platform/stock.Demand()` does.

**Function `refresh_product_stock()`** + 6 statement-level triggers on `ingredients`, `units`, `recipes`, `recipe_ingredients`, `recipe_steps` and `product_items`: every write recomputes `products.stock` from the view, so it is refreshed even for writes that never go through the API. No trigger exists on `products` itself (that is what prevents recursion).

## Core services

### `compose.yaml` (production)

Networks: `edge`, `internal`. Volumes: `pgdata` (named by `PGDATA_VOLUME`), `grafana_data`, `promdata`.

| Service      | Image / build                                        | Ports                | Notes                                          |
| ------------ | ---------------------------------------------------- | -------------------- | ---------------------------------------------- |
| `nginx`      | root `Containerfile` (node build → `nginx:alpine-slim`) | `80:80`, `443:443` | mounts `./certs` (ro); depends `anubis`         |
| `anubis`     | `ghcr.io/techarohq/anubis:v1.28.2`                   | — (internal `:8923`) | `TARGET=http://nginx:8080`; depends `backend`  |
| `backend`    | `golang:1.27-alpine` build → `FROM scratch`          | — (internal 8080)    | healthcheck `/app/server -healthcheck`; depends `postgres` |
| `grafana`    | `grafana:13.3.0`                                     | `127.0.0.1:3000`     | provisioned datasource + dashboards, `grafana_data` |
| `prometheus` | `prom/prometheus:v3.16.0`                            | `127.0.0.1:9090`     | 15 d retention, scrapes `backend:8080`          |
| `postgres`   | `postgres:18-alpine`                                 | — (internal 5432)    | healthcheck `pg_isready`                        |

### `compose.dev.yaml` (development overlay)

```sh
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml up frontend backend-dev
```

| Service       | Image / build                          | Ports            | Volumes                                       |
| ------------- | -------------------------------------- | ---------------- | --------------------------------------------- |
| `frontend`    | `node:24-alpine` (`corepack && pnpm dev`) | `127.0.0.1:5173` | `./frontend:/app` + `frontend_node_modules`   |
| `backend-dev` | `Containerfile.dev` (Go + air)         | `127.0.0.1:8080` | `./backend:/app` + `go_mod_cache`, `go_build_cache` |

Always name services explicitly; a bare `up -d` would also start the production stack.

### Request flow

```
browser ─:443 TLS→ nginx ─┬─ /health → backend            (bypasses Anubis)
                          ├─ /api/   → backend            (direct: fetch() cannot solve the PoW challenge)
                          └─ /       → Anubis → nginx :8080 (SPA + /api proxy) → backend
```

- One TLS block serves both `localhost` and `admin.localhost` (same bundle; the router branches on hostname).
- `/metrics` never crosses Nginx/Anubis — only Prometheus (internal) scrapes it.

### Observability

- **Prometheus** (`prometheus/prometheus.yml`): jobs `backend` → `backend:8080` and `prometheus` → `localhost:9090`, `scrape_interval 15s`.
- **Grafana** (http://localhost:3000, admin/admin): datasource provisioned at `http://prometheus:9090`; dashboards in folder `Backend` (`requests`, `http-status`, `db-queries`, `cache`), `allowUiUpdates: true`, stored in `grafana_data`.

### Go packages (`backend/internal/`)

| Package                  | Role                                                                                 |
| ------------------------ | ------------------------------------------------------------------------------------ |
| `api/`                   | composition root (repo → service → handler) + all routes; chain `RequestID → Logger → Instrument → Recover → mux` |
| `features/admin/`        | sale reports + suppliers                                                             |
| `features/auth/`         | `jwt.go` (HS256), `refresh.go` (rotation + reuse detection), `password.go` (argon2id), `config.go` (env), `handler.go` (`RequireAuth` Bearer-only, cookies) |
| `features/ingredient|inventory|product|recipe|sales|unit/` | vertical slices: handler → service → repository; `sales` owns the create transaction (stock + price side effects) |
| `platform/apperr/`       | error contract → HTTP status                                                          |
| `platform/cache/`        | cache-aside with manual TTL (`CACHE_TTL`), lazy expiry, write invalidation, hit/miss metrics |
| `platform/cost/`         | `recipes.total_price` cache: `AffectedCTE` (subrecipe ancestors, cycle-safe) + `RecalculateFromSeeds` from raw ingredients |
| `platform/price/`        | `products.price` cache: write-through invalidation, `Recalculate` runs inside the caller's transaction |
| `platform/stock/`        | `Demand()` expands bundles recursively with the same per-portion formula the `product_stock` view uses; `Reserve()`/`Release()` lock rows `FOR UPDATE` in stable order (no deadlock); shortage → `409`, caller rolls back |
| `platform/db/`           | pgx pool, DSN, `.env.dev` loader, embedded migrations, PG error mapping, query tracer/observer |
| `platform/httpx|logger|middleware|metrics/` | JSON helpers, `slog`, RequestID/Logger/Recover, RED + business + cache + DB metrics |

Rules: handlers never see SQL; services never see `net/http`/pgx; validation order is part of the API contract; metrics fire only after commit; `main.go` is the only wiring point.
