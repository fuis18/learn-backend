# 07-auth — Learning

## Domains / topics

- **Password hashing with argon2id** — salted, memory-hard hashing stored as PHC strings (`$argon2id$...`).
- **Server-side sessions** — an opaque random token in the cookie, its SHA-256 stored in PostgreSQL (`sessions` table).
- **Session cookie attributes** — `httpOnly`, `Secure`, `SameSite`, absolute expiry, and why the raw token never lives in the database.
- **Auth middleware** — protecting routes (`/api/products`, `/api/sales`) while `/health`, `/metrics` and the auth endpoints stay public.
- **Register / login / logout / me flow** — the four endpoints and their status codes (`201`, `200`, `204`, `401`).
- **Dev containers** — the backend running under `air` with hot reload inside a container (`compose.dev.yaml`).
- **Prometheus & metrics** — `/metrics`, scrape targets, RED metrics (`http_requests_total`, duration histogram, in-flight) and business counters.
- **CSV / XLSX / ODS import-export** — `papaparse` and `xlsx` on the client for bulk data (SheetJS reads and writes `.ods` workbooks too).
- **Environment separation** — `.env` (production stack) vs `.env.dev` (development overlay) and isolated `PGDATA_VOLUME`s.

## Project questions

1. Why hash passwords with argon2id instead of bcrypt or a plain SHA-256?
2. What is a PHC string and what information does it carry besides the hash?
3. Why does the database store the SHA-256 of the session token instead of the token itself?
4. Which of `httpOnly`, `Secure` and `SameSite` stops which specific attack?
5. Why does the session have an absolute expiry instead of sliding expiry only?
6. How does the auth middleware decide which routes require a session — and why are `/health` and `/metrics` public?
7. What is the difference between `204 No Content` and `200 OK` on `logout`, and why `401` after it?
8. Why label Prometheus series with the route template (`GET /api/products/{id}`) instead of the raw path?
9. What does a `rate(http_requests_total[5m])` query tell you that a raw counter does not?
10. Why can't `POSTGRES_PASSWORD` be changed just by editing `.env` — what role does the volume play?
