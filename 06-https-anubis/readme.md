```sh
# Install the local CA on your system
mkcert -install

# Create a folder for the certificates in the root of your project
mkdir -p certs

# Generate the certificate and private key for localhost and test domains
mkcert -key-file certs/key.pem -cert-file certs/cert.pem localhost 127.0.0.1 ::1

sudo sysctl net.ipv4.ip_unprivileged_port_start=80
echo "net.ipv4.ip_unprivileged_port_start=80" | sudo tee /etc/sysctl.d/20-unprivileged-ports.conf
```

## Backend

```sh
cd backend
go mod init react-compose
go get github.com/jackc/pgx/v5/pgxpool
go get github.com/joho/godotenv
```

## Frontend

```sh
cd frontend
pnpm init

pnpm add -E react react-dom react-router
pnpm add -E zustand zod react-hook-form @hookform/resolvers
pnpm add -E @tanstack/react-table tanstack/react-query

pnpm add -D -E typescript vite @types/react @types/react-dom @vitejs/plugin-react
pnpm add -D -E tailwindcss @tailwindcss/vite oxlint

pnpm dlx shadcn@latest init -t vite

pnpm dlx shadcn@latest add form input button label
pnpm dlx shadcn@latest add table pagination
pnpm dlx shadcn@latest add dialog button-group

pnpm dlx shadcn@latest add checkbox calendar popover
pnpm dlx shadcn@latest add combobox

pnpm dev
pnpm lint
```

## Comandos

```sh
# start everything
podman-compose up

# build the app
podman-compose build

# stop
podman-compose down
# stop + delete the data volume
podman-compose down -v

podman logs -f backend-postgres-app

# Para entrar a psql:
podman exec -it backend-postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

## Tests

```sh
podman-compose down -v
hurl --test test.hurl
```
