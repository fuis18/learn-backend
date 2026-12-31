# 07-auth — Setup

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
go mod init auth
go get github.com/jackc/pgx/v5/pgxpool
go get github.com/joho/godotenv
go get github.com/prometheus/client_golang/prometheus
go get golang.org/x/crypto/argon2
```

Module: `auth` (Go 1.27). Direct dependencies: `pgx/v5`, `godotenv`, `client_golang` (Prometheus), `x/crypto` (argon2id).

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
pnpm dlx shadcn@latest add card field

pnpm add -E papaparse xlsx
pnpm add -E -D @types/papaparse

pnpm add -D -E rollup-plugin-visualizer

pnpm dev
pnpm lint
```

### Dev tooling

- **Air** (live reload): `backend/.air.toml` + `backend/Containerfile.dev` (`go install github.com/air-verse/air@v1.67.4`), watches `go/sql/mod/sum`, graceful SIGTERM.
- **Vitest**: `frontend/vitest.config.ts` (jsdom, setup `src/test/setup.ts`, `@` alias).

## API endpoints

Registered in `backend/internal/api/routes.go`. Errors: `{"error": "..."}` mapped by `httpx.WriteError` (`400` invalid, `401` unauthorized, `404` not found, `409` conflict, `500` internal). Unknown method on a known path → `405`.

### Public

| Method | Route                | Description                                                                                                         |
| ------ | -------------------- | ------------------------------------------------------------------------------------------------------------------- |
| GET    | `/metrics`           | Prometheus exposition; internal network only, never proxied by Nginx                                                |
| GET    | `/health`            | PostgreSQL ping (300 ms) → `200` `{"status":"ok",...}` / `503` down                                                 |
| GET    | `/api/health`        | Same handler under `/api`                                                                                           |
| POST   | `/api/auth/register` | Validate (username ≤80, email, password 8–128) → argon2id hash → `201` + session cookie; `409` duplicate email      |
| POST   | `/api/auth/login`    | `200` + session cookie; `401` generic `invalid email or password` (timing equalizer: dummy hash for unknown emails) |
| POST   | `/api/auth/logout`   | Deletes the server-side session, clears the cookie (`Max-Age=0`) → `204`                                            |

### Session-protected (`RequireAuth`, no cookie → `401`)

| Method | Route                    | Description                                                                                                                                                                                              |
| ------ | ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| GET    | `/api/auth/me`           | Current user → `200` / `401`                                                                                                                                                                             |
| GET    | `/api/products`          | List; filters `?code=` (digits), `?name=` (exact, ci), `?like=` (ci, max 20)                                                                                                                             |
| POST   | `/api/products`          | Create → `201` + `Location`; `code` optional (sequence)                                                                                                                                                  |
| GET    | `/api/products/{id}`     | Detail → `200` / `400` bad id / `404`                                                                                                                                                                    |
| PATCH  | `/api/products/{id}`     | Partial update of `code`/`name`/`price`                                                                                                                                                                  |
| DELETE | `/api/products/{id}`     | Delete → `204`; `409` when the product has sales                                                                                                                                                         |
| GET    | `/api/sales`             | Paginated list → `200 {items, count, total, reportedIds}` (`total` excludes reported sales). Params: `limit` 1–100, `offset`, `from`/`to` (`YYYY-MM-DD`), `timeFrom`/`timeTo` (`HH:MM`), always in pairs |
| POST   | `/api/sales`             | Create → `201`; server recomputes `total`; single transaction (sale + items)                                                                                                                             |
| GET    | `/api/sales/export`      | All sales + items matching the filter, no pagination → `200 {sales, items}`                                                                                                                              |
| GET    | `/api/sales/{id}/items`  | Lines joined with products → `200` / `404`                                                                                                                                                               |
| POST   | `/api/sales/{id}/report` | Report → `201`; `409` already reported                                                                                                                                                                   |
| GET    | `/api/sales/{id}/report` | Report → `200` / `404`                                                                                                                                                                                   |
| DELETE | `/api/sales/{id}/report` | Cancel → `204` / `404`                                                                                                                                                                                   |
| DELETE | `/api/sales/{id}`        | Delete → `204` (items + report cascade)                                                                                                                                                                  |

### Auth security model

- Passwords: argon2id PHC strings (m=65536, t=3, p=2, 16-byte salt, 32-byte key, constant-time verify).
- Cookie `session`: raw 32-byte base64url opaque token; the database stores only its **SHA-256** (`sessions.token_hash`), so a dump cannot be replayed as a session.
- Flags: `Path=/`, `HttpOnly`, `SameSite=Lax`, `Secure` (prod only), `MaxAge=SESSION_TTL`.
- Phase 7 has no HMAC signing; phase 8 adds `SESSION_SECRET`.

## Environment

### `.env` (production stack)

```env
DB_USER=app
DB_PASSWORD=PasswordSecure123app
DB_NAME=app
PGDATA_VOLUME=learn-backend-07-pgdata
SESSION_TTL=168h
COMPOSE_PROFILES=prod
```

### `.env.dev` (development overlay)

Same variables with `DB_USER=fuis18` and `PGDATA_VOLUME=learn-backend-07-pgdata-dev`.
The dev stack runs over plain `http://localhost:5173`, so the cookie is not `Secure` there.

**Rules:**

1. The dev stack must pass `--env-file .env.dev` explicitly (otherwise Compose loads `.env`).
2. Compose fails fast with `${VAR:?...}`.
3. `.env.local` is git-ignored for real secrets; the host `go run .` loads only `.env.dev`.

Also set by Compose: backend `DB_HOST=postgres`, `DB_PORT=5432`, `DB_SSLMODE=disable`, `SESSION_COOKIE_SECURE=true` (prod), `LOG_FORMAT=json`, `LOG_LEVEL=debug`; frontend `API_PROXY_TARGET`.

## Frontend features

```
src/
├── app/          main.tsx (QueryClientProvider + ErrorBoundary + ConnectionBanner),
│                 Router.tsx, App.tsx (Header + Outlet)
├── components/   Header, AlertDialog, ConnectionBanner, ErrorBoundary, ErrorState,
│                 ExportDialog, DetailsDialog, FormDialog, PaginationTable + ui/ (16 shadcn)
├── features/     auth/ products/ registry/ sales/  (each: api/ components/ hooks/ types/)
├── hooks/        useAlert, usePagination
├── lib/          api.ts (apiFetch + ApiError + `auth:unauthorized` event), health.ts,
│                 date.ts, saveFile.ts (blob download)
├── store/        themeStore, connectivityStore, focusPreferenceStore (zustand)
└── test/         setup.ts, utils.tsx
```

- **Routing & guards** — `PublicOnly` (`/login`, `/register`) and `RequireAuth` (`/`, `/products`, `/sales`); any `401` from `apiFetch` fires `auth:unauthorized` → cached user cleared → redirect to `/login` with `state.from`.
- **Auth UI** — `login-form` / `signup-form` with `react-hook-form` + `zod` (password 8–128, `confirmPassword` refine); a `409` sets the error on the email field.
- **Auth hooks** — `useMe` (`["auth","me"]`, `401 → null`, no retry), `useLogin`/`useRegister` (seed cache, clear `["products"]`/`["sales"]`), `useLogout`.
- **CSV/XLSX/ODS import-export** — `papaparse` + `xlsx` dynamically imported: product import (drag & drop, upsert by code), product export, sales export (`GET /api/sales/export` → CSV pair or 2-sheet workbook), saved via `saveFile.ts` (SheetJS also reads and writes `.ods`).
- **Registry** — POS table with focus management, product lookup, live total, double-submit guard → `createSale`.
- **Sales** — server-side pagination, date/time range filters with `react-day-picker`, reported rows highlighted via `reportedIds`.
- **Connectivity** — `connectivityStore` polls `/api/health` (30 s / 5 s first retry) and shows a "API unreachable" banner.
- **Testing** — Vitest + Testing Library: guards, auth forms, `useAuth`, auth API/types.

## SQL tables

Migrations embedded (`//go:embed`), applied alphabetically, one transaction per file, tracked in `schema_migrations(version, applied_at)`.

### `001_create_users.sql`

| Column          | Type              | Notes                       |
| --------------- | ----------------- | --------------------------- |
| `id`            | `BIGINT IDENTITY` | `PRIMARY KEY`               |
| `username`      | `TEXT`            | `NOT NULL`                  |
| `email`         | `TEXT`            | `NOT NULL`, `UNIQUE`        |
| `password_hash` | `TEXT`            | `NOT NULL` (argon2id PHC)   |
| `created_at`    | `TIMESTAMPTZ`     | `NOT NULL`, `DEFAULT now()` |

- Unique index `users_email_lower_key ON users (lower(email))` — case-insensitive uniqueness.

### `002_create_sessions.sql`

| Column       | Type          | Notes                                              |
| ------------ | ------------- | -------------------------------------------------- |
| `token_hash` | `BYTEA`       | `PRIMARY KEY` — SHA-256 of the opaque cookie token |
| `user_id`    | `BIGINT`      | `NOT NULL`, FK → `users(id)` `ON DELETE CASCADE`   |
| `created_at` | `TIMESTAMPTZ` | `NOT NULL`, `DEFAULT NOW()`                        |
| `expires_at` | `TIMESTAMPTZ` | `NOT NULL`                                         |

- Indexes on `sessions(user_id)` and `sessions(expires_at)` (expiry cleanup).

### `003_create_products.sql`

| Column  | Type            | Notes                                                                                      |
| ------- | --------------- | ------------------------------------------------------------------------------------------ |
| `id`    | `SERIAL`        | `PRIMARY KEY`                                                                              |
| `code`  | `TEXT`          | `NOT NULL`, `DEFAULT (nextval('products_code_seq'))::text`, `UNIQUE` (`products_code_key`) |
| `name`  | `TEXT`          | `NOT NULL`; index `products_name_idx ON (lower(name))` (non-unique)                        |
| `price` | `NUMERIC(10,2)` | `NOT NULL`, `DEFAULT 0`                                                                    |

### `004_create_sales.sql`

**`sales`**: `id` (`BIGINT IDENTITY` PK), `date` (`TIMESTAMP NOT NULL DEFAULT NOW()`), `total` (`NUMERIC(12,2) NOT NULL`).

**`sales_items`**: `id` (PK), `sale_id` (FK → `sales` `ON DELETE CASCADE`), `product_id` (FK → `products`), `price_at_sale` (`NUMERIC(10,2) CHECK >= 0`), `quantity` (`INTEGER CHECK > 0`); unique index `idx_sale_product (sale_id, product_id)`.

### `005_create_sale_reports.sql`

| Column        | Type              | Notes                                                                        |
| ------------- | ----------------- | ---------------------------------------------------------------------------- |
| `id`          | `BIGINT IDENTITY` | `PRIMARY KEY`                                                                |
| `sale_id`     | `BIGINT`          | `NOT NULL`, `UNIQUE` (one report per sale), FK → `sales` `ON DELETE CASCADE` |
| `reason`      | `TEXT`            | `NOT NULL`                                                                   |
| `reported_at` | `TIMESTAMPTZ`     | `NOT NULL`, `DEFAULT NOW()`                                                  |

No views in this phase.

## Core services

### `compose.yaml` (production)

Networks: `edge`, `internal`. Volumes: `pgdata` (name from `PGDATA_VOLUME`), `promdata`.

| Service      | Image / build                                           | Ports                | Networks       | Depends on                             |
| ------------ | ------------------------------------------------------- | -------------------- | -------------- | -------------------------------------- |
| `nginx`      | root `Containerfile` (node build → `nginx:alpine-slim`) | `80:80`, `443:443`   | edge, internal | `anubis`; mounts `./certs` (ro)        |
| `anubis`     | `ghcr.io/techarohq/anubis:v1.28.2`                      | — (internal `:8923`) | edge, internal | `backend` (`service_healthy`)          |
| `backend`    | `golang:1.27-alpine` build → `FROM scratch`             | — (internal 8080)    | internal       | `postgres` (`service_healthy`)         |
| `prometheus` | `prom/prometheus:v3.16.0`                               | `127.0.0.1:9090`     | internal       | 15 d retention, scrapes `backend:8080` |
| `postgres`   | `postgres:18-alpine`                                    | — (internal 5432)    | internal       | healthcheck `pg_isready`               |

### `compose.dev.yaml` (development overlay)

```sh
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml up
# with Prometheus
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml --profile metrics up
```

| Service       | Image / build                             | Ports            | Volumes                                             |
| ------------- | ----------------------------------------- | ---------------- | --------------------------------------------------- |
| `frontend`    | `node:24-alpine` (`corepack && pnpm dev`) | `127.0.0.1:5173` | `./frontend:/app` + `frontend_node_modules`         |
| `backend-dev` | `Containerfile.dev` (golang + air)        | `127.0.0.1:8080` | `./backend:/app` + `go_mod_cache`, `go_build_cache` |

Profiles: `prod` runs `nginx`/`anubis`/`backend`, `dev` runs `frontend`/`backend-dev`, `metrics` runs `prometheus`. `postgres` has no profile and starts as a dependency. `backend-dev` has the network alias `backend` so `prometheus.yml` scrapes it in dev too.

The default profile comes from `COMPOSE_PROFILES` in the env file: `.env` sets `prod` (bare `podman-compose up` starts production), `.env.dev` sets `dev`. `metrics` is always opt-in with `--profile metrics`.

### Request flow

```
browser → nginx :443 (TLS) → Anubis (PoW) → nginx :8080 (SPA / /api proxy) → Go :8080
                                                                          ↘ /metrics (internal only)
```

- `/health` on `:443` bypasses Anubis; `/metrics` is never proxied through Nginx — only Prometheus (internal network) scrapes it.

### Go packages (`backend/internal/`)

| Package                | Role                                                                                                                                             |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| `api/`                 | `api.go` composition root (repo → service → handler, middleware chain), `routes.go` (all routes)                                                 |
| `features/auth/`       | config (env), handler (`RequireAuth`, cookies), `password.go` (argon2id), `session.go` (token + SHA-256), repository, service (timing-equalizer) |
| `features/health/`     | ping with 300 ms budget → 200/503                                                                                                                |
| `features/product/`    | handler → service (validation/conflicts) → repository (search limit 20)                                                                          |
| `features/sales/`      | filters, total recompute, reports, transactional create                                                                                          |
| `platform/apperr/`     | `Error{Kind}` → HTTP status mapping                                                                                                              |
| `platform/db/`         | pgxpool, DSN, `.env.dev` loader, embedded migrations, PG error helpers, query tracer                                                             |
| `platform/httpx/`      | `WriteJSON`, `ReadJSON` (`DisallowUnknownFields`), `PathID`, `WriteError`                                                                        |
| `platform/logger/`     | `slog` setup, request-scoped logger in context                                                                                                   |
| `platform/middleware/` | `RequestID` → `Logger` → `Recover`                                                                                                               |
| `platform/metrics/`    | `promhttp` handler, `Instrument` RED middleware, business counters, DB pool collector                                                            |

Layering: `handler → service → repository → PostgreSQL` — handlers never write SQL, services never touch `net/http`/pgx, repositories never choose status codes. Middleware order: `RequestID(Logger(Instrument(Recover(mux))))`.
