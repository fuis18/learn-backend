# 05-react-compose — Learning

## Domains / topics

- **React & Vite** — SPA as a separate client: component model, hooks, client-side routing (`react-router`), and the Vite dev server with HMR running on the host.
- **Layer-based architecture (client)** — the frontend is organized by layers (api → stores → components) instead of by feature.
- **Nginx as a gateway** — one public entrypoint that serves the built `dist/` and reverse-proxies `/api/` to the `backend` service; in development Vite proxies `/api` to `localhost:8080`.
- **Podman Compose multi-service** — PostgreSQL, backend and Nginx wired together on one network, with the backend containerized for the first time.
- **Data fetching on the client** — `@tanstack/react-query` for caching/invalidation of API responses and `zustand` for client state.
- **Forms & validation** — `react-hook-form` + `zod` + `@hookform/resolvers` to validate on the client before hitting the API.
- **Table UI** — `@tanstack/react-table` + shadcn/ui (`table`, `pagination`, `dialog`, `form`) for CRUD screens.
- **Observability** — `log/slog` structured logging on the server.
- **API design refinement** — the products API drops `PUT` in favor of `PATCH` (partial update) and generates the `code` in the database.

## Project questions

1. Why does Nginx exist in the stack instead of exposing the Go server directly on port 80/443?
2. What is the difference between the development path (Vite proxy) and the production path (Nginx serving `dist/`), and why do both need to proxy `/api`?
3. Which problem does `@tanstack/react-query` solve that a plain `fetch` inside `useEffect` does not?
4. Where does `zustand` fit compared to React Query — what kind of state belongs in each?
5. Why validate with `zod` on the client even though the server also validates the same fields?
6. What does `PATCH` with only some fields mean contractually, and why was `PUT` removed?
7. What changes in your Go server when it runs inside a container — how does it reach PostgreSQL by service name instead of `localhost`?
8. Why does the `Location` header (`201` + `Location`) matter for a REST client?
9. What does `log/slog` give you over `fmt.Println` when you read the container logs?
