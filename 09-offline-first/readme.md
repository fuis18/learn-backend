# 09-offline-first

## Start

### Certificates

```sh
# Install the local CA on your system
mkcert -install
mkdir -p certs

# Generate the certificate and private key for localhost, the admin
# subdomain and the loopback addresses. mkcert reads every hostname
# passed on the command line and adds them all to the SAN extension,
# so a single cert covers both the main app and the admin subdomain.
mkcert -key-file certs/key.pem -cert-file certs/cert.pem localhost 127.0.0.1 ::1 admin.localhost

sudo sysctl net.ipv4.ip_unprivileged_port_start=80
echo "net.ipv4.ip_unprivileged_port_start=80" | sudo tee /etc/sysctl.d/20-unprivileged-ports.conf
```

The admin subdomain resolves to `127.0.0.1` on every modern browser
(`*.localhost` is special-cased in the HTML spec), so no `/etc/hosts`
entry is needed. If your browser does not resolve `admin.localhost`,
add it to `/etc/hosts`:

```sh
echo "127.0.0.1 admin.localhost" | sudo tee -a /etc/hosts
```

### Backend

```sh
cd backend
go mod init react-compose
go get github.com/jackc/pgx/v5/pgxpool
go get github.com/joho/godotenv
go get github.com/prometheus/client_golang/prometheus
go get golang.org/x/crypto/argon2
```

### Frontend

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
pnpm dlx shadcn@latest add accordion

pnpm add -E papaparse xlsx
pnpm add -E -D @types/papaparse

pnpm add -D -E rollup-plugin-visualizer

pnpm dev
pnpm lint
```

## Environment

The committed `.env` (production stack) and `.env.dev` (development overlay)
are **local fixtures, not real credentials**. They are versioned so the stack
works out of the box; both use throwaway values and the databases never leave
this machine.

If you ever need real secrets, keep them out of git:

```sh
cp .env .env.local
# edit .env.local
podman-compose --env-file .env.local up
```

`.env.local` is ignored by git. Never commit it.

The production and development stacks are isolated by `PGDATA_VOLUME`
(`learn-backend-09-pgdata` vs `learn-backend-09-pgdata-dev`), so they never
share a database. PostgreSQL only applies `POSTGRES_PASSWORD` when it first
initializes a volume: after changing the password, either recreate the stack
with `podman-compose down -v` (this deletes the data) or run `ALTER USER`
inside the running database.

## Develop

```sh
# lift postgres -> backend-dev (air) -> vite
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml up frontend backend-dev

# The app with HMR: edit on the host and the browser updates automatically
#   main app:    http://localhost:5173
#   admin subdomain: http://admin.localhost:5173
http://localhost:5173
```

## Production

```sh
# start the production stack
podman-compose  up
# rebuild the images
podman-compose build

# stop
podman-compose  down
# stop + delete the production data volume (the next start re-initializes the DB)
podman-compose  down -v
```

> **This iteration reshaped the schema in place** (presentations moved out of
> inventory, inventory became stock, product items point at ingredients). The
> migration files were edited directly, so a volume created by the previous
> iteration is not compatible: run `podman-compose down -v` (and the same for
> the dev volume) before the first `up` of this code.

## Pricing model

Ingredients have no price of their own. A **presentation** (admin, under
`/api/admin/presentations`) is what a supplier sells of an ingredient: how
much a package contains (in any compatible unit) and the price of that
package.

- **Recipe and product lines** cost their ingredients through
  `best_presentation_line_cost` (migration 004): pick the presentation whose
  package is the closest one that still covers what the line needs — a big
  recipe takes the big presentation, a small recipe the small one — and pay
  it proportionally to what is used; the leftover is never charged. When no
  single package covers the need, the biggest one is bought (still charged by
  what is used). Same size, the cheapest offer wins.
- **Inventory** is stock: one row per named stock of an ingredient, the
  accumulated quantity always in the ingredient's own unit. Stock is added
  with `POST /api/inventory/{id}/stock` in any compatible unit (2 kg on a
  gram-measured ingredient becomes +2000).
- **The quote** (`GET /api/inventory/quote`) answers "who sells me this much
  of this ingredient and for how much": every presentation with the packages
  it would take, the total price, what arrives, what is left over and a
  score — total price + leftover value — so the buyer balances what they pay
  against what they do not need. Lowest score wins; confirming adds what
  physically arrives to the stock.

## Auth model

The auth is now **stateless JWT with a rotating refresh token**. Two
credentials are issued at login:

- **Access token (HS256 JWT, default 15 minutes)** returned in the JSON body
  of `register`, `login` and `refresh`. The SPA keeps it in memory only
  (Zustand store, not localStorage) and sends it as
  `Authorization: Bearer <token>` on every API call. The token is stateless:
  the backend only verifies its signature and expiry, it never looks the
  access token up in the database.
- **Refresh token (opaque random bytes signed with HMAC-SHA256, default 7
  days)** stored in an HttpOnly, Secure (in production), SameSite=Lax cookie
  scoped to `/api/auth`. The cookie has **no `Domain` attribute**, so it is
  host-only: `localhost` and `admin.localhost` each keep their own session
  and a login on one host does not authenticate the other. Browsers treat
  `localhost` as a public suffix and silently drop `Domain=localhost` when
  the response comes from a subdomain, so a shared cookie is not an option
  with these hostnames (use a real parent domain such as `.food.test` if
  you want one session for both).

Endpoints:

- `POST /api/auth/register` → `201`, `{ user, access_token, expires_in }`
  - `Set-Cookie: refresh_token=...`.
- `POST /api/auth/login` → `200`, same body + cookie.
- `POST /api/auth/refresh` → `200`, same body + a **rotated** refresh cookie.
  The old refresh token is invalidated atomically; reusing it returns `401`
  (the legitimate client must log in again).
- `POST /api/auth/logout` → `204`, deletes the server-side refresh token and
  clears the cookie.
- `GET /api/auth/me` → `200` with the current user, `401` without a valid
  access token.

Passwords are still stored as argon2id PHC strings. The cookie only contains
the opaque refresh token plus an HMAC signature; PostgreSQL stores the
SHA-256 of that token, so a database dump cannot be replayed as a refresh.

`/api/products`, `/api/sales`, `/api/admin/*` and every other business
endpoint require the access JWT. `/health`, `/api/health`, `/metrics` and
the auth endpoints (register, login, refresh) are public.

## Admin subdomain

The admin subdomain (`admin.localhost`) hosts `Sale reports`, `Suppliers`
and their `Presentations` under `/api/admin/*`:

- `GET /api/admin/sale-reports` → `200` with the review queue: every
  reported sale with its reason and status (`pending` → `approved`),
  newest report first.
- `POST /api/admin/sale-reports/{id}/approve` → `204` (`409` when the
  report is already approved, `404` when the sale was never reported).
- `DELETE /api/admin/sale-reports/{id}` → `204`, cancels the report and
  puts the sale back into the totals (`404` when not reported).
- `GET /api/admin/suppliers` → `200` with the suppliers list.
- `POST /api/admin/suppliers` → `201` with the created supplier.
- `GET /api/admin/suppliers/{id}` → `200` with the supplier and its
  presentation count.
- `PATCH /api/admin/suppliers/{id}` → `200` with the updated supplier.
- `DELETE /api/admin/suppliers/{id}` → `204` (the presentations go with
  it and the affected recipes are recalculated in the same transaction).
- `GET /api/admin/presentations` → `200` with every presentation
  (`?ingredientId=` filters one ingredient, `?like=` searches by ingredient
  or supplier name).
- `POST /api/admin/presentations` → `201` with the created presentation
  (supplier + ingredient + package + price).
- `GET /api/admin/presentations/{id}` → `200` with the row and its
  derived price per base unit.
- `PATCH /api/admin/presentations/{id}` → `200` with the row after the
  patch (recipes and products recalculated in the same transaction).
- `DELETE /api/admin/presentations/{id}` → `204`.

The stock and quote endpoints stay on the main subdomain:

- `POST /api/inventory/{id}/stock` → `200` with the row after the addition
  (the quantity may arrive in any compatible unit and is converted to the
  ingredient's own unit).
- `GET /api/inventory/quote?ingredientId=&quantity=&unitId=` → `200` with
  the supplier comparison for buying that much of that ingredient.

Reporting a sale itself stays on the main subdomain:
`POST /api/sales/{id}/report` flags the sale (reason required); the
review (view reason, approve, cancel, delete) happens on the admin
subdomain.

Access is enforced at the API level (any authenticated user can reach
`/api/admin/*` in this iteration; a `RequireAdmin` role check is a planned
follow-up). The SPA shell on the admin subdomain reuses the same login
and signup forms as the main app, so the auth flow is identical on both
hosts.

## Prometheus

```sh
# UI: targets, service discovery and the graph view (host browser)
http://localhost:9090

# the targets API (JSON): job, health and last scrape of every target
curl http://localhost:9090/api/v1/targets
```

Every metric is declared in one place: `backend/internal/platform/metrics/metrics.go`.
The scrape target is a single one (`backend:8080`), so all routes are covered.

| Group                | Metrics                                                                                                                               |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| HTTP (RED)           | `http_requests_total`, `http_request_duration_seconds`, `http_requests_in_flight`                                                     |
| Business (products)  | `products_created_total`                                                                                                              |
| Business (sales)     | `sales_created_total`, `sale_total_amount`                                                                                            |
| Business (catalog)   | `ingredients_created_total`, `inventory_created_total`, `presentations_created_total`, `units_created_total`, `recipes_created_total` |
| Business (auth)      | `auth_registrations_total`, `auth_logins_total`, `auth_failed_logins_total`                                                           |
| Database pool        | `db_pool_connections`, `db_pool_max_connections`                                                                                      |
| Go runtime / process | `go_*`, `process_*` (registered by the client library)                                                                                |

The HTTP metrics label every series with `route` (`GET /api/products/{id}`),
never with the raw path, so ids do not multiply the number of series.
Requests that match no route fall back to `unmatched`.

Useful queries:

```promql
# requests per second by route
sum by (route) (rate(http_requests_total[5m]))

# error ratio: 5xx over the total
sum(rate(http_requests_total{status=~"5.."}[5m]))
  / sum(rate(http_requests_total[5m]))

# p95 latency per route
histogram_quantile(0.95,
  sum by (route, le) (rate(http_request_duration_seconds_bucket[5m])))

# products created in the last hour
increase(products_created_total[1h])
```

## Grafana

```sh
# UI (host browser) — first login: admin / admin
http://localhost:3000
```

Grafana starts with the Prometheus datasource already provisioned
(`grafana/provisioning/datasources/prometheus.yml`), pointed at
`http://prometheus:9090` over the internal network. It is bound to the host
loopback, like Prometheus, so dashboards are never reachable from outside
the machine.

```sh
# production stack
podman-compose up prometheus grafana

# development stack (same Grafana, dev backend metrics)
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml up -d prometheus grafana
```

Dashboards are built from the UI on top of the metrics listed above; they
live in the `grafana_data` volume, so they survive `down` (only
`down -v` removes them).

## Tests

Unit tests (no database needed):

```sh
cd backend && go test ./...
cd frontend && pnpm test
```

End-to-end. The Hurl suite registers a throwaway account with a random email,
keeps its session cookie and then exercises products and sales through the
public TLS entrypoint. Start the production stack first (see "Production"):

```sh
hurl --test --insecure test.hurl
```

The suite runs sequentially, so the cookie set by `register`/`login` is reused
by later requests. `logout` and the 401 checks assert that protected endpoints
are locked again after the session is deleted.
