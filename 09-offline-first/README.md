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
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml up frontend backend-dev

# The app with HMR
#   main app:       http://localhost:5173
#   admin subdomain: http://admin.localhost:5173
```

### Production

```sh
# start the production stack
podman-compose up
# rebuild the images
podman-compose build

# stop
podman-compose down
# stop + delete the production data volume (the next start re-initializes the DB)
podman-compose down -v
```

The app: https://localhost · Admin: https://admin.localhost · Prometheus: http://localhost:9090 · Grafana: http://localhost:3000 (admin/admin)

## Tests

Unit tests (no database needed):

```sh
cd backend && go test ./...
cd frontend && pnpm test
```

End-to-end (start the production stack first):

```sh
hurl --test --insecure test.hurl
```

The Hurl suite registers a throwaway account, keeps the access token and then exercises auth, units, ingredients, suppliers, inventory (quote), products, sales and reports through the public TLS entrypoint.
