# 04-podman-postgres — Learning

## Domains / topics

- **Containerization** — `Containerfile`: building a reproducible Go binary image instead of running on the host.
- **Podman Compose** — declarative stack (`compose.yaml`): services, ports, volumes, environment and dependencies between containers.
- **PostgreSQL** — persistent storage replacing the in-memory model; `pgx` pool (`pgxpool`) for connections.
- **Container networking** — reaching the database as `postgres:5432` by service name instead of `localhost`.
- **Environment variables & `.env`** — `godotenv` and the `DB_*` configuration (host, port, user, password, database).
- **Migrations** — `db/migrate.go` + `db/migrations/001_create_products.sql` applied in order at startup, and why they are versioned files.
- **Volumes** — data surviving `podman-compose down`, and `down -v` as the destructive reset.
- **Dev vs prod parity** — running the server on the host against the containerized database (`go run .` + `localhost:5432`).
- **Errors as a contract** — `409` on duplicate `code`, `500` on database failures.

## Project questions

1. Why does the app connect to `postgres:5432` inside Compose but to `localhost:5432` from the host — what provides that name resolution?
2. What is the difference between `podman-compose down` and `down -v`, and what data does each one leave behind?
3. Why apply migrations automatically at startup — what are the risks of that choice in a real team?
4. What does a connection pool (`pgxpool`) protect you from, and what happens when it is exhausted?
5. Why is `POSTGRES_PASSWORD` only applied when the volume is first initialized?
6. What makes a migration "forward-only", and what happens if you edit `001_create_products.sql` after it ran?
7. Why is the `code` column unique — how does the database enforce what the application would otherwise check?
8. What does the `Location` header of `201` point to after a create, and who uses it?
9. Which parts of your `.env` must never be committed, and how do fixtures solve the "works out of the box" problem?
10. Why put the database in its own container instead of installing PostgreSQL directly on the machine?
