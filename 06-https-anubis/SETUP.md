# 06-https-anubis — Setup

## Project setup

### Certificates (local TLS)

```sh
mkcert -install
mkdir -p certs
mkcert -key-file certs/key.pem -cert-file certs/cert.pem localhost 127.0.0.1 ::1
```

Nginx mounts `./certs:/etc/nginx/certs:ro` and reads `cert.pem` / `key.pem`.

### Backend (Go)

```sh
cd backend
go mod init https-anubis
go get github.com/jackc/pgx/v5/pgxpool
go get github.com/joho/godotenv
```

Module: `https-anubis` (Go 1.27). Direct dependencies: `pgx/v5`, `godotenv`.

### Frontend (pnpm)

```sh
cd frontend
pnpm init

pnpm add -E react react-dom react-router
pnpm add -E zustand zod react-hook-form @hookform/resolvers
pnpm add -E @tanstack/react-table tanstack/react-query

pnpm add -D -E typescript vite @types/react @types/react-dom @vitejs/plugin-react
pnpm add -D -E tailwindcss @tailwindcss/vite oxlint

pnpm dlx shadcn@latest init -t vite

pnpm dlx shadcn@latest add form input button label
pnpm dlx shadcn@latest add table pagination
pnpm dlx shadcn@latest add dialog button-group

pnpm dlx shadcn@latest add checkbox calendar popover
pnpm dlx shadcn@latest add combobox

pnpm dev
pnpm lint
```

## API endpoints

JSON only, behind TLS through Nginx (`https://localhost/api/...`). Errors are `{"error": "..."}`; 500s always return `internal server error` (cause logged with `request_id`). Unmatched methods on registered paths return `405`.

### Health

| Method | Route           | Description                                                          |
| ------ | --------------- | -------------------------------------------------------------------- |
| GET    | `/health`       | Pings PostgreSQL (300 ms) → `200` `{"status":"ok",...}` / `503` down. Bypasses Anubis |
| GET    | `/api/health`   | Same handler under `/api`                                            |

### Products

| Method | Route                  | Description                                                                 |
| ------ | ---------------------- | --------------------------------------------------------------------------- |
| GET    | `/api/products`        | List (ordered by id). Filters: `?code=` (digits), `?name=` (case-insensitive exact), `?like=` (ILIKE, `LIMIT 20`) |
| POST   | `/api/products`        | Create → `201` + `Location`; `code` optional (sequence-generated), `stock` optional (default `0`) |
| GET    | `/api/products/{id}`   | Detail → `200` / `400` bad id / `404`                                      |
| PATCH  | `/api/products/{id}`   | Partial update of `code`/`name`/`price`/`stock`                            |
| DELETE | `/api/products/{id}`   | Delete → `204`; `409` when the product has sales (FK)                      |

### Sales

| Method | Route                      | Description                                                                 |
| ------ | -------------------------- | --------------------------------------------------------------------------- |
| GET    | `/api/sales`               | Paginated list → `200 {items, count, total, reportedIds}`. Params: `limit` (1–100, default 10), `offset`, `from`/`to` (`YYYY-MM-DD`, paired), `timeFrom`/`timeTo` (`HH:MM`, paired) |
| POST   | `/api/sales`               | Create → `201` + `Location`; server recomputes `total` (Σ qty×price, 2 dp); single transaction (sale + items) |
| GET    | `/api/sales/export`        | All sales + items for the same date filter, no pagination → `200 {sales, items}` |
| GET    | `/api/sales/{id}/items`    | Items joined with products → `200` / `400` / `404`                          |
| DELETE | `/api/sales/{id}`          | Delete → `204` (items + report cascade)                                     |

### Sale reports

| Method | Route                         | Description                                            |
| ------ | ----------------------------- | ------------------------------------------------------ |
| POST   | `/api/sales/{id}/report`      | Report a sale → `201`; `409` already reported           |
| GET    | `/api/sales/{id}/report`      | Current report → `200` / `404`                         |
| DELETE | `/api/sales/{id}/report`      | Cancel report → `204` / `404`                          |

Validation highlights: `400` on unknown fields, non-digit `code`, blank/whitespace name, negative price, negative stock, empty sale items, bad/incomplete/inverted filter params; `409` on duplicate name (checked in Go), duplicate `code`, or a sale already reported.

## Environment (`.env`)

Committed as a local fixture (throwaway values). Compose requires every variable (`${DB_USER:?...}`).

| Variable      | Value                 | Description                                                       |
| ------------- | --------------------- | ----------------------------------------------------------------- |
| `DB_USER`     | `app`                 | PostgreSQL role → `POSTGRES_USER`, backend `DB_USER`, healthcheck |
| `DB_PASSWORD` | `PasswordSecure123app`| Password for the role → `POSTGRES_PASSWORD`, backend `DB_PASSWORD`|
| `DB_NAME`     | `app`                 | Database name → `POSTGRES_DB`, backend `DB_NAME`                  |

Set by Compose (not in `.env`): backend `DB_HOST=postgres`, `DB_PORT=5432`, `DB_SSLMODE=disable`, `LOG_FORMAT=json`, `LOG_LEVEL=debug`; Anubis `TARGET=http://nginx:8080`, `BIND=:8923`.

## Frontend features

Feature-based structure (`src/features/`), three routes:

```
src/
├── app/          main.tsx (QueryClientProvider), App.tsx (Header + Suspense + Outlet), Router.tsx
├── pages/        Registry.tsx, Products.tsx, Sales.tsx (thin wrappers)
├── components/   Header (nav: Registry / Products / Sales + theme), FormDialog,
│                 AlertDialog, DetailsDialog, PaginationTable, ui/ (14 shadcn)
├── features/
│   ├── products/ api, components (table, dialog, form), hooks/useProducts, types
│   ├── sales/    api, components (table, options with calendar range, report dialogs), hooks/useSales
│   └── registry/ keyboard-focusable cells, combobox lookups, submit service, focus config
├── hooks/        useAlert, usePagination
├── lib/          api.ts (apiFetch → /api), date.ts (America/Lima helpers)
├── store/        themeStore, focusPreferenceStore (zustand, persisted)
└── config.ts     page size 10, USD/EUR/PEN formatters (Intl)
```

- **Routing** — `react-router` v8: `/` → Registry, `/products` → Products, `/sales` → Sales.
- **Registry** — point-of-sale screen: focusable code/name cells, product lookup by code or `?like` combobox, row add/delete, live total, builds a `CreateSale` and submits it.
- **Sales** — server-side pagination, date/time filters with `react-day-picker` ranges, report/cancel dialogs, `reportedIds` highlight.
- **Forms** — `react-hook-form` + `zod` with duplicate code/name pre-checks; PATCH sends only dirty fields.
- **Tables** — `@tanstack/react-table` hooks per feature with sorting/pagination.
- **State** — React Query for server state, zustand for theme and focus preference.

## SQL tables

Migrations embedded (`//go:embed`), applied alphabetically, tracked in `schema_migrations(version, applied_at)`.

### `001_create_products.sql`

| Column  | Type            | Notes                                                         |
| ------- | --------------- | ------------------------------------------------------------- |
| `id`    | `SERIAL`        | `PRIMARY KEY`                                                 |
| `code`  | `TEXT`          | `NOT NULL`, `DEFAULT (nextval('products_code_seq'))::text`, `UNIQUE` (`products_code_key`) |
| `name`  | `TEXT`          | `NOT NULL`; expression index `products_name_idx ON (lower(name))` (non-unique; duplicate check in Go) |
| `price` | `NUMERIC(10,2)` | `NOT NULL`, `DEFAULT 0`                                       |
| `stock` | `INTEGER`       | `NOT NULL`, `DEFAULT 0`                                       |

### `002_create_sales.sql`

**`sales`**

| Column  | Type            | Notes                          |
| ------- | --------------- | ------------------------------ |
| `id`    | `BIGINT IDENTITY` | `PRIMARY KEY`               |
| `date`  | `TIMESTAMP`     | `NOT NULL`, `DEFAULT NOW()`    |
| `total` | `NUMERIC(12,2)` | `NOT NULL`                     |

**`sales_items`**

| Column          | Type            | Notes                                                        |
| --------------- | --------------- | ------------------------------------------------------------ |
| `id`            | `BIGINT IDENTITY` | `PRIMARY KEY`                                              |
| `sale_id`       | `BIGINT`        | `NOT NULL`, FK → `sales(id)` `ON DELETE CASCADE`             |
| `product_id`    | `BIGINT`        | `NOT NULL`, FK → `products(id)`                              |
| `price_at_sale` | `NUMERIC(10,2)` | `NOT NULL`, `CHECK (>= 0)` — price snapshot at sale time     |
| `quantity`      | `INTEGER`       | `NOT NULL`, `DEFAULT 0`, `CHECK (> 0)`                       |

- Unique index `idx_sale_product ON sales_items (sale_id, product_id)` — one row per product per sale.

### `003_create_sale_reports.sql`

| Column        | Type           | Notes                                              |
| ------------- | -------------- | -------------------------------------------------- |
| `id`          | `BIGINT IDENTITY` | `PRIMARY KEY`                                   |
| `sale_id`     | `BIGINT`       | `NOT NULL`, `UNIQUE` (one report per sale), FK → `sales(id)` `ON DELETE CASCADE` |
| `reason`      | `TEXT`         | `NOT NULL`                                         |
| `reported_at` | `TIMESTAMPTZ`  | `NOT NULL`, `DEFAULT NOW()`                        |

## Core services

### `compose.yaml`

Networks: `edge` (public) and `internal` (isolated).

| Service    | Image / build                                  | Ports          | Networks        | Depends on                     |
| ---------- | ---------------------------------------------- | -------------- | --------------- | ------------------------------ |
| `nginx`    | root `Containerfile` (node build → `nginx:alpine-slim`) | `80:80`, `443:443` | edge, internal | `anubis`; mounts `./certs` (ro) |
| `anubis`   | `ghcr.io/techarohq/anubis:v1.28.2`             | — (internal `:8923`) | edge, internal | `backend` (`service_healthy`)  |
| `backend`  | `golang:1.27-alpine` build → `FROM scratch`    | — (internal 8080) | internal        | `postgres` (`service_healthy`) |
| `postgres` | `postgres:18-alpine`                           | — (internal 5432) | internal        | healthcheck `pg_isready`       |

Top-level volume: `pgdata`.

### Request flow

```
browser → nginx :443 (TLS termination) → Anubis (proof-of-work) → nginx :8080 (SPA / /api proxy) → Go :8080
```

- `:80` → `301` redirect to HTTPS.
- `/health` on `:443` goes straight to the backend, bypassing Anubis so health checks never solve a challenge.
- `/api/` is proxied to `http://backend:8080` only on Nginx's internal `:8080` listener (not published).
- The backend binary supports `-healthcheck` (self-GET `/health`) so the scratch image needs no shell.

### Go packages (`backend/`)

| Package        | Role                                                                            |
| -------------- | ------------------------------------------------------------------------------- |
| `main.go`      | `-healthcheck` mode, `logger.Setup`, `db.Connect` + `db.Migrate`, routes, `:8080` |
| `controllers/` | `health.go`, `products.go`, `sales.go` (list/export/items/reports/delete), `helpers.go` (`readJSON` with `DisallowUnknownFields`, PG error mapping 23505/23503, Lima↔UTC filter validation) |
| `db/`          | `db.go` (pgxpool), `migrate.go` (embedded migrations), `tracer.go`, `migrations/` |
| `logger/`      | `slog` from `LOG_FORMAT`/`LOG_LEVEL`, request-scoped logger in context           |
| `middleware/`  | `RequestID` → `Logger` → `Recover`                                               |
| `models/`      | `Product`, `ProductPatch`, `Sale`, `SaleItem`, `SaleReport`, response types      |
