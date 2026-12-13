# 08-cache-aside

## Start

### Certificates

```sh
# Install the local CA on your system
mkcert -install
mkdir -p certs

# Generate the certificate and private key for localhost and test domains
mkcert -key-file certs/key.pem -cert-file certs/cert.pem localhost 127.0.0.1 ::1

sudo sysctl net.ipv4.ip_unprivileged_port_start=80
echo "net.ipv4.ip_unprivileged_port_start=80" | sudo tee /etc/sysctl.d/20-unprivileged-ports.conf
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
pnpm dlx shadcn@latest add card field select accordion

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
(`learn-backend-08-pgdata` vs `learn-backend-08-pgdata-dev`), so they never
share a database. PostgreSQL only applies `POSTGRES_PASSWORD` when it first
initializes a volume: after changing the password, either recreate the stack
with `podman-compose down -v` (this deletes the data) or run `ALTER USER`
inside the running database.

## Develop

```sh
# lift postgres -> backend-dev (air) -> vite
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml up frontend backend-dev

# The app with HMR: edit on the host and the browser updates automatically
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

## Auth model

- `POST /api/auth/register` → `201`, creates the account and logs it in.
- `POST /api/auth/login` → `200`, opens a new session.
- `POST /api/auth/logout` → `204`, deletes the server-side session.
- `GET /api/auth/me` → `200` with the current user (`401` without a session).

Passwords are stored as argon2id PHC strings. The cookie only contains an
opaque random token plus an HMAC signature; PostgreSQL stores the SHA-256 of
that token, so a database dump cannot be replayed as a session. `/api/products`
and `/api/sales` require the cookie; `/health`, `/api/health`, `/metrics` and
the auth endpoints are public.

## Prometheus

```sh
# UI: targets, service discovery and the graph view (host browser)
http://localhost:9090

# the targets API (JSON): job, health and last scrape of every target
curl http://localhost:9090/api/v1/targets
```

Every metric is declared in one place: `backend/internal/platform/metrics/metrics.go`.
The scrape target is a single one (`backend:8080`), so all routes are covered.

| Group                | Metrics                                                                                                |
| -------------------- | ------------------------------------------------------------------------------------------------------ |
| HTTP (RED)           | `http_requests_total`, `http_request_duration_seconds`, `http_requests_in_flight`                      |
| Business (products)  | `products_created_total`                                                                               |
| Business (sales)     | `sales_created_total`, `sale_total_amount`                                                             |
| Business (catalog)   | `ingredients_created_total`, `inventory_created_total`, `units_created_total`, `recipes_created_total` |
| Business (auth)      | `auth_registrations_total`, `auth_logins_total`, `auth_failed_logins_total`                            |
| Database pool        | `db_pool_connections`, `db_pool_max_connections`                                                       |
| Go runtime / process | `go_*`, `process_*` (registered by the client library)                                                 |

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
