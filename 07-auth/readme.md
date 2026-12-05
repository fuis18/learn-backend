# 07-auth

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
pnpm dlx shadcn@latest add card field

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
(`learn-backend-07-pgdata` vs `learn-backend-07-pgdata-dev`), so they never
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

Passwords are stored as argon2id PHC strings. The cookie carries only the
opaque random token; PostgreSQL stores the SHA-256 of that token, so a
database dump cannot be replayed as a session. `/api/products` and `/api/sales`
require the cookie; `/health`, `/api/health`, `/metrics` and the auth
endpoints are public. Phase 8 introduces an HMAC signature on the cookie so
forged values can be rejected before the database lookup.

## Prometheus

```sh
# UI: targets, service discovery and the graph view (host browser)
http://localhost:9090
```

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
