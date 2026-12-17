# 07-auth

A user logs into the app and stays authenticated: argon2id password hashing, server-side sessions with an opaque token in an HttpOnly cookie, route protection, plus Prometheus metrics and CSV/XLSX import-export.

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

The app: https://localhost · Prometheus: http://localhost:9090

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

The Hurl suite registers a throwaway account, keeps its session cookie and then exercises products and sales through the public TLS entrypoint.
