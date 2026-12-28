# 05-react-compose

The client becomes a React SPA and the stack gains Nginx as a gateway: in development Vite runs on the host and proxies `/api` to the Go server; in the production-like stack Nginx serves the built `dist/` and reverse-proxies `/api/` to the `backend` service.

## Start

### Production

```sh
# start the whole stack (PostgreSQL + backend + Nginx)
podman-compose up

# rebuild the images
podman-compose build

# stop
podman-compose down
# stop + delete the data volume (the next start re-initializes the DB)
podman-compose down -v
```

The app: http://localhost:3000

### Development

```sh
# database
podman-compose up -d postgres

# API on :8080 (reads .env, connects to localhost:5432)
cd backend && go run .

# SPA with HMR on :5173 (proxies /api to :8080)
cd frontend && pnpm dev
```

The app with hot reload: http://localhost:5173

## Tests

```sh
# backend unit tests (no database needed: the pool is mocked with pgxmock v6) with 100% coverage
cd backend && go test -cover ./...
go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out
# lint
cd backend && golangci-lint run ./...
```

```sh
# start from a clean database first
podman-compose down -v
podman-compose up -d

# end-to-end suite (SPA assets + products API through Nginx)
hurl --test test.hurl
```
