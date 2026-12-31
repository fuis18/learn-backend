# 07-auth

A user logs into the app and stays authenticated: argon2id password hashing, server-side sessions with an opaque token in an HttpOnly cookie, route protection, plus Prometheus metrics and CSV/XLSX/ODS import-export.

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

### Development

```sh
# lift postgres -> backend-dev (air) -> vite
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml up

# with Prometheus (metrics UI on http://localhost:9090)
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml --profile metrics up

# The app with HMR: edit on the host and the browser updates automatically
http://localhost:5173
```

### Production

```sh
# start the production stack (the default: .env sets COMPOSE_PROFILES=prod)
podman-compose up
# the production stack plus Prometheus
podman-compose --profile metrics up
# rebuild the images
podman-compose build

# stop
podman-compose down
# stop + delete the production data volume (the next start re-initializes the DB)
podman-compose down -v
```

Profiles:

- `prod` (nginx, anubis, backend; default with `.env`),
- `dev` (frontend, backend-dev; default with `.env.dev`),
- `metrics` (prometheus; opt-in with `--profile metrics`).
- `postgres` has no profile and starts as a dependency.

The app: https://localhost · Prometheus: http://localhost:9090

## Tests

Unit tests (no database needed):

```sh
# backend unit tests (the pool is mocked with pgxmock v6)
cd backend && go test -cover ./...
go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out
# lint
cd backend && golangci-lint run ./...
```

```sh
cd frontend && pnpm test
```

End-to-end (start the production stack first):

```sh
hurl --test --insecure test.hurl
```

The Hurl suite registers a throwaway account, keeps its session cookie and then exercises products and sales through the public TLS entrypoint.
