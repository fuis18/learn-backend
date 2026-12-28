# 06-https-anubis

The browser trusts a local certificate (HTTPS on `localhost`) and every request goes through Anubis, which presents bots with a proof-of-work challenge before they can reach the app. The client is reorganized by feature and a second API resource (`sales`) is added.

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

### Stack

```sh
# start everything (PostgreSQL + backend + Nginx + Anubis)
podman-compose up

# rebuild the images
podman-compose build

# stop
podman-compose down
# stop + delete the data volume (the next start re-initializes the DB)
podman-compose down -v

# logs
podman logs -f learn-backend-06-backend

# psql shell
podman exec -it learn-backend-06-database psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"
```

The app: https://localhost (port 80 redirects to HTTPS).

## Tests

```sh
# backend unit tests (no database needed: the pool is mocked with pgxmock v6) with 100% coverage
cd backend && go test -cover ./...
go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out
# lint
cd backend && golangci-lint run ./...
```

```sh
# fresh database first
podman-compose down -v
podman-compose up -d

# end-to-end suite over TLS (self-signed cert → --insecure)
hurl --test --insecure test.hurl
```
