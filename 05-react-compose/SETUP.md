# 05-react-compose — Setup

## Project setup

### Backend (Go)

```sh
cd backend
go mod init react-compose
go get github.com/jackc/pgx/v5/pgxpool
go get github.com/joho/godotenv
```

Module: `react-compose` (Go 1.27). Direct dependencies: `pgx/v5` (connection pool), `godotenv` (`.env` loading).

### Frontend (pnpm)

```sh
cd frontend
pnpm init

pnpm add -E react react-dom react-router
pnpm add -E tailwindcss @tailwindcss/vite
pnpm add -E zustand zod react-hook-form @hookform/resolvers
pnpm add -E @tanstack/react-table tanstack/react-query

pnpm add -D -E typescript vite @types/react @types/react-dom @vitejs/plugin-react
pnpm add -D -E oxlint

pnpm dlx shadcn@latest init -t vite

pnpm dlx shadcn@latest add form input button label
pnpm dlx shadcn@latest add table pagination
pnpm dlx shadcn@latest add dialog button-group

pnpm dev
pnpm lint
```

## API endpoints

JSON only, via `/api` on the Nginx (`:3000`) or Vite (`:5173`) proxy. Errors are `{"error": "..."}`.

| Method   | Route                 | Description                                                                    |
| -------- | --------------------- | ------------------------------------------------------------------------------ |
| GET      | `/health`             | Direct on `:8080` (not proxied): pings PostgreSQL → `200` JSON `{"status":"ok", "checks":{"postgres":...}}`, `503` when down |
| GET      | `/api/products`       | List all products (ordered by id) → `200` array (never `null`)                 |
| POST     | `/api/products`       | Create → `201` + `Location: /api/products/{id}`; `code` optional (sequence-generated), `stock` optional (default `0`) |
| GET      | `/api/products/{id}`  | Product detail                                                                |
| PATCH    | `/api/products/{id}`  | Update only the fields provided (`code`, `name`, `price`, `stock`)            |
| DELETE   | `/api/products/{id}`  | Delete → `204`                                                                 |

Validation and error codes:

- `400` — invalid JSON, unknown fields, non-numeric id, empty PATCH, blank name, `price < 0`, `stock < 0`, non-digit `code`.
- `404` — product not found.
- `409` — duplicate `code`.
- `500` — internal error (details logged with `request_id`, generic body returned).

Manual checks:

```sh
xh GET http://localhost:3000/
xh GET http://localhost:8080/health
xh GET http://localhost:3000/api/products
xh POST http://localhost:3000/api/products name=Keyboard price:=50.5 stock:=3
xh GET http://localhost:3000/api/products/1
xh PATCH http://localhost:3000/api/products/1 price:=60
xh PATCH http://localhost:3000/api/products/1 stock:=10
xh DELETE http://localhost:3000/api/products/1
```

## Environment (`.env`)

Committed as a local fixture (throwaway values) so the stack works out of the box. Compose requires every variable (`${DB_USER:?...}`); the backend loads it with `godotenv` on the host and never overrides container env.

| Variable     | Value                 | Description                                                        |
| ------------ | --------------------- | ------------------------------------------------------------------ |
| `DB_USER`    | `fuis18`              | PostgreSQL role → `POSTGRES_USER`, backend `DB_USER`, healthcheck  |
| `DB_PASSWORD`| `PasswordSecure123app`| Password for the role → `POSTGRES_PASSWORD`, backend `DB_PASSWORD` |
| `DB_NAME`    | `app`                 | Database name → `POSTGRES_DB`, backend `DB_NAME`                   |

Set by Compose (not in `.env`): `DB_HOST=postgres`, `DB_PORT=5432`, `DB_SSLMODE=disable`, `LOG_FORMAT=json`, `LOG_LEVEL=debug`.

## Frontend features

Single screen (**Products**) organized in layers:

```
src/
├── app/            main.tsx (QueryClientProvider), App.tsx (Header + Outlet), Router.tsx, index.css
├── components/     Header, FormDialog, AlertDialog, PaginationTable
│   ├── products/   ProductsTable, ProductForm, ProductDialog, DeleteRow, columns, useProductsTable
│   └── ui/         shadcn: button, button-group, dialog, input, input-group, label,
│                   pagination, separator, table, textarea
├── hooks/          useProducts (React Query), usePagination, useAlert
├── lib/            api.ts (apiFetch → /api, ApiError), table-features.ts
├── pages/          Products.tsx
├── services/       products.ts (CRUD + client-side code/name lookups)
├── store/          themeStore.ts (zustand: light/dark persisted to localStorage)
└── types/          products.ts (zod schema), alert.ts, react-table.d.ts
```

- **Routing** — `react-router` v8: `/` → Products, inside the `App` layout (Header + `Outlet`).
- **Server state** — `@tanstack/react-query`: `["products"]` query; mutations invalidate the key after create/update/delete.
- **Forms** — `react-hook-form` + `zod` (`code` optional digits, `name` 3–30, `price` positive, `stock` integer ≥ 0); edit mode sends only dirty fields as `PATCH`.
- **Tables** — `@tanstack/react-table` with sorting + client-side pagination (page size 10), `Intl.NumberFormat` price cells.
- **API layer** — `lib/api.ts` `apiFetch` prefixes `/api`, parses `{"error"}` into `ApiError(message, status)`, returns `undefined` on `204`.
- **Theme** — zustand store toggling `.dark`, persisted to `localStorage` with `prefers-color-scheme` fallback.

## SQL tables

Migrations embedded (`//go:embed migrations/*.sql`), applied alphabetically, each in its own transaction, tracked in `schema_migrations`.

### `001_create_products.sql`

| Column  | Type          | Notes                                                       |
| ------- | ------------- | ----------------------------------------------------------- |
| `id`    | `SERIAL`      | `PRIMARY KEY`                                               |
| `code`  | `TEXT`        | `NOT NULL`, `DEFAULT (nextval('products_code_seq'))::text`, `UNIQUE` (`products_code_key`) |
| `name`  | `TEXT`        | `NOT NULL`                                                  |
| `price` | `NUMERIC(10,2)` | `NOT NULL`, `DEFAULT 0`                                   |
| `stock` | `INTEGER`       | `NOT NULL`, `DEFAULT 0`                                   |

- Sequence `products_code_seq` generates the fallback `code`; the app bumps it with `setval` after explicit-code inserts.
- Index `products_name_idx ON products (name)`.
- `schema_migrations(version TEXT PK, applied_at TIMESTAMPTZ DEFAULT now())` is created by the runner.

## Core services

### `compose.yaml`

| Service    | Image / build                      | Ports         | Volumes        | Depends on                     |
| ---------- | ---------------------------------- | ------------- | -------------- | ------------------------------ |
| `nginx`    | `learn-backend-05-nginx` (root `Containerfile`: node build → `nginx:alpine-slim`) | `3000:80` | — | `backend`                      |
| `backend`  | `learn-backend-05-backend` (`golang:1.27-alpine` build → `FROM scratch`, user 65532) | `8080:8080` | — | `postgres` (`service_healthy`) |
| `postgres` | `postgres:18-alpine`               | `5432:5432`   | `pgdata:/var/lib/postgresql` | healthcheck `pg_isready`   |

Single default network (all services can resolve each other by service name).

### Nginx (`nginx/nginx.conf`)

- `location /` → `try_files $uri $uri/ /index.html` (SPA fallback for React Router).
- `location /api/` → `proxy_pass http://backend:8080` with `X-Real-IP` / `X-Forwarded-*` headers.

### Go packages (`backend/`)

| Package      | Role                                                                       |
| ------------ | -------------------------------------------------------------------------- |
| `main.go`    | `logger.Setup` → `db.Connect` → `db.Migrate` → routes → middleware chain → `:8080` server |
| `controllers/` | `health.go` (ping), `products.go` (CRUD), `helpers.go` (`writeJSON`, `readJSON` with `DisallowUnknownFields`, `parseID`, unique-violation mapping) |
| `db/`        | `db.go` (pgxpool + DSN from `DB_*`), `migrate.go` (embedded migrations), `tracer.go` (SQL logging), `migrations/` |
| `logger/`    | `slog` setup from `LOG_FORMAT` / `LOG_LEVEL`, request-scoped logger in context |
| `middleware/`| `RequestID` → `Logger` (status-aware levels) → `Recover` (panic → `500`)   |
| `models/`    | `Product`, `ProductPatch`                                                  |

Middleware order: `RequestID(Logger(Recover(mux)))`.
