# 09-offline-first

The client is built to survive a flaky network: connectivity monitoring, automatic token refresh and query recovery instead of spurious errors. The auth becomes stateless JWT with a rotating refresh token, an admin subdomain (`admin.localhost`) is added, and products/prices/stock are derived and cached in the database through transactions.

## Start

### Certificates

```sh
# Install the local CA on your system
mkcert -install
mkdir -p certs

# One cert covers both hosts: the app and the admin subdomain
mkcert -key-file certs/key.pem -cert-file certs/cert.pem localhost 127.0.0.1 ::1 admin.localhost

sudo sysctl net.ipv4.ip_unprivileged_port_start=80
echo "net.ipv4.ip_unprivileged_port_start=80" | sudo tee /etc/sysctl.d/20-unprivileged-ports.conf
```

> This iteration reshaped the schema in place: run `podman-compose down -v` (and the same for the dev volume) before the first `up` of this code.

### Development

```sh
# lift postgres -> backend-dev (air) -> vite
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml up

# with Prometheus + Grafana (http://localhost:9090, http://localhost:3000)
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml --profile metrics up

# The app with HMR
#   main app:       http://localhost:5173
#   admin subdomain: http://admin.localhost:5173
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

The app: https://localhost · Admin: https://admin.localhost · Prometheus: http://localhost:9090 · Grafana: http://localhost:3000 (admin/admin)

Profiles:

- `prod` (nginx, anubis, backend; default with `.env`),
- `dev` (frontend, backend-dev; default with `.env.dev`)
- `metrics` (prometheus, grafana; opt-in with `--profile metrics`).
- `postgres` has no profile and starts as a dependency.

## Offline

The production build ships a hand-written Service Worker (`frontend/src/sw/`, built as the last step of `pnpm build`): the app shell is precached on install, static assets are served from the cache, and successful `GET /api/*` answers are saved so they can be replayed offline — also when the network is up but the backend is not: a `500/502/503/504` from the proxy means the backend never answered, so the saved copy speaks instead. Writes are never cached — offline they fail immediately at the `apiMutation` choke point ("You're offline. This change was not sent."), and the UI shows "Showing saved data" whenever what you see came from the cache instead of the network.

To try it (the worker only registers in a production build, never in dev):

```sh
cd frontend
pnpm build
pnpm preview        # http://localhost:4173, /api proxied to :8080
```

1. Log in and click around — the reads you trigger are being saved.
2. DevTools → Network → **Offline**, then reload: the app comes back from the cache, still logged in (no bounce to `/login`).
3. Try a mutation: it fails fast with the offline message; the banner tells you the data on screen is saved.
4. Untick **Offline**: the next read comes from the network and clears the "saved data" banner.
5. Stop the backend (`podman-compose --env-file .env down backend`) instead: the network is up, but the proxy can only answer `502`. Reload and click around — the reads keep coming from the saved data, with the "saved data" banner and the connection banner both telling the truth. Start the backend again and the next read is fresh. (If the reads stay broken after starting it, nginx is still holding the backend's old IP — it resolves the upstream once at startup: `podman exec learn-backend-09-nginx nginx -s reload`.)

`GET /api/health` is deliberately never cached, so the connectivity banner keeps telling the truth while offline and while the backend is down.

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

The Hurl suite registers a throwaway account, keeps the access token and then exercises auth, units, ingredients, suppliers, inventory (quote), products (including the price cache, the derived `stock` and the bulk import), sales (including the stock movement and its `409` on shortage) and reports through the public TLS entrypoint. It seeds its own data and deletes it at the end, so it can be re-run (a fresh database is recommended).
