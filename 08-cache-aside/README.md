# 08-cache-aside

Reads that repeat are memoized in the process: an in-process `map` with a manual TTL (`CACHE_TTL`) and lazy expiration, invalidated right where the data is written — consult fast without punishing the database. On top of that, data that is read is stored as cached columns (`recipes.total_price`, `products.price`) and refreshed in the same transaction that invalidates it — reads never aggregate. The stack adds Grafana, the catalog grows to five resources (products, sales, ingredients, inventory, recipes) and the session cookie is now HMAC-signed.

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

# with Prometheus + Grafana (http://localhost:9090, http://localhost:3000)
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml --profile metrics up

# The app with HMR: edit on the host and the browser updates automatically
http://localhost:5173
```

### Production

```sh
# start the production stack
podman-compose up
# the production stack plus Prometheus + Grafana
podman-compose --profile metrics up
# rebuild the images
podman-compose build

# stop
podman-compose down
# stop + delete the production data volume (the next start re-initializes the DB)
podman-compose down -v
```

The app: https://localhost · Prometheus: http://localhost:9090 · Grafana: http://localhost:3000 (admin/admin)

Profiles:

- `prod` (nginx, anubis, backend; default with `.env`),
- `dev` (frontend, backend-dev; default with `.env.dev`)
- `metrics` (prometheus, grafana; opt-in with `--profile metrics`).
- `postgres` has no profile and starts as a dependency.

Observability only:

```sh
podman-compose --profile metrics up prometheus grafana
# development stack (same Grafana, dev backend metrics)
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml --profile metrics up prometheus grafana
```

## Tests

Unit tests (no database needed):

```sh
cd backend && go test ./...
cd backend && golangci-lint run ./...
cd frontend && pnpm test
```

End-to-end (start the production stack first):

```sh
hurl --test --insecure test.hurl
```

The suite registers a throwaway account and exercises units, ingredients, inventory, products (including the price cache, the derived `stock` and the bulk import), sales (including the stock movement and its `409` on shortage) and reports through the public TLS entrypoint. It seeds its own data and deletes it at the end, so it can be re-run (a fresh database is recommended).
