# 08-cache-aside

Data that is read is stored as cached columns (`recipes.total_price`, `products.price`) and refreshed in the same transaction that invalidates it — reads never aggregate. The stack adds Grafana, the catalog grows to five resources (products, sales, ingredients, inventory, recipes) and the session cookie is now HMAC-signed.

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
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml up frontend backend-dev

# The app with HMR: edit on the host and the browser updates automatically
http://localhost:5173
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

The app: https://localhost · Prometheus: http://localhost:9090 · Grafana: http://localhost:3000 (admin/admin)

Observability only:

```sh
podman-compose up prometheus grafana
# development stack (same Grafana, dev backend metrics)
podman-compose --env-file .env.dev -f compose.yaml -f compose.dev.yaml up -d prometheus grafana
```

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

The suite registers a throwaway account and exercises units, ingredients, inventory, products (including the price cache), sales (including stock movement) and reports through the public TLS entrypoint.
