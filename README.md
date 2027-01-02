# 🗺️ Roadmap to learn Backend with Go

## Stage 1 - Routing and handlers

Building a simple server: a single binary that listens and responds. The goal is to understand what happens between a request arriving and a response leaving.

Folder: `01-server/`

- **Server (Go)**
- **Testing:**
  - **test.hurl**
  - **xh (HTTP client)**

![Stage 01](./assets/01-general.png)

## Stage 2 - MVC, HTML forms and templates

The project no longer fits in one file: logic is organized into models, controllers and views, and responses gain structure through templates.

Folder: `02-server-client/`

- Server (Go)
- **Client (views)**
- Testing:
  - test.hurl
  - xh (HTTP client)
  - **go test (server)**

![Stage 02](./assets/02-general.png)

## Stage 3 - JSON API, middlewares and consumption with fetch

The server stops only rendering pages: it exposes an API that speaks JSON with the five verbs, and the browser consumes it with fetch.

Folder: `03-api-json/`

<details>
<summary>JSON · Middlewares</summary>

- Server (Go)
  - **JSON (API consumption)**
  - **Middlewares (Logger, Recover)**
- Client (views)
- Testing:
  - test.hurl
  - xh (HTTP client)
  - go test (server)

</details>

![Stage 03](./assets/03-general.png)

## Stage 4 - PostgreSQL, Podman networks and migrations

Data survives a restart: the server is containerized, a database enters the scene and the containers learn to talk to each other.

Folder: `04-podman-postgres/`

<details>
<summary>New · Postgres · Compose</summary>

- Client (views)
- **Podman Compose:**
  - **PostgreSQL**
  - Server (Go)
    - JSON (API consumption)
    - Middlewares (Logger, Recover)
    - **Migrations**
- Testing:
  - test.hurl
  - xh (HTTP client)
  - go test (server)

</details>

![Stage 04](./assets/04-general.png)

## Stage 5 - React and Nginx

The client moves to React and the stack gains a new service: Nginx enters as a gateway. In development, Vite runs on the host with a proxy to the api; in the stack, Nginx serves the built `dist/`.

Folder: `05-react-compose/`

<details>
<summary>New · React · Nginx</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (API consumption)
    - Middlewares (Logger, Recover)
    - Migrations
  - **Nginx (dist/ + /api)**
    - **Client (layer-based)**
      - **React & Vite**
      - **1 api (products)**
- Testing:
  - test.hurl
  - xh (HTTP client)
  - go test (server)
- **Observability:**
  - **log/slog**

</details>

![Stage 05](./assets/05-general.png)

## Stage 6 - Local HTTPS and Anubis

The browser trusts the local certificate and bots meet a proof-of-work challenge before touching the app.

Folder: `06-https-anubis/`

<details>
<summary>New · HTTPS · Anubis</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (API consumption)
    - Middlewares (Logger, Recover)
    - Migrations
  - Nginx (dist/ + /api)
  - **Anubis**
  - **Networks isolation**
- **Client (feature-based)**
  - React & Vite
  - **2 apis (products, sales)**
  - **API client (single fetch wrapper)**
- **Security:**
  - **mkcert**
- Testing:
  - test.hurl
  - go test (server)
  - **Vitest (client)**
- Observability:
  - log/slog

</details>

![Stage 06](./assets/06-general.png)

![Anubis](./assets/06-anubis.png)

## Stage 7 — Auth: sessions and passwords

The server remembers no one: each request arrives as a stranger. With login, someone enters the app and stays identified on all following visits.

Folder: `07-auth/`

<details>
<summary>New · Auth · Sessions · Testing</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (API consumption)
    - Middlewares (Logger, Recover, **Auth**)
    - Migrations
    - **password hashing (argon2)**
  - Nginx (dist/ + /api)
  - Anubis
  - Networks isolation
  - **Dev Container**
- Client (feature-based)
  - React & Vite
  - 2 apis (products, sales)
  - API client (single fetch wrapper)
- Security:
  - mkcert
  - **server-side sessions**
    - **opaque token**
    - **session cookie (httpOnly, Secure, absolute expiry)**
- Testing:
  - test.hurl
  - go test (server)
  - Vitest (client)
  - **csv or xlsx import/export**
- Observability:
  - log/slog
  - **Prometheus (/metrics)**

</details>

![Stage 7](./assets/07-general.png)

![Prometheus](./assets/07-prometheus.png)

## Stage 8 - In-memory Cache-Aside

What is read many times is kept in the process memory and invalidated right where it is written: fast queries without punishing the database.

Folder: `08-cache-aside/`

<details open>
<summary>New · Cache-aside · Signed cookie</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (API consumption)
    - Middlewares (Logger, Recover, Auth)
    - Migrations
    - password hashing (argon2)
    - **cache-aside**
      - **manual TTL (map + lazy expiration)**
  - Nginx (dist/ + /api)
  - Anubis
  - Networks isolation
  - Dev Container
- Client (feature-based)
  - **Responsive,** React & Vite
  - 5 apis (products, sales, **ingredients**, **inventory, recipes**)
  - API client (single fetch wrapper)
- Security:
  - mkcert
  - server-side sessions
    - opaque token
    - session cookie (httpOnly, Secure, absolute expiry)
      - **signed cookie (HMAC)**
- Testing:
  - test.hurl
  - go test (server)
  - Vitest (client)
  - csv or xlsx import/export
- Observability:
  - log/slog
  - Prometheus (/metrics)
  - **Grafana**
    - **datasource**

</details>

![Stage 8](./assets/08-general.png)

![Grafana](./assets/08-grafana.png)

## Stage 9 - Offline-First in the browser

The connection disappears and the client stays alive: the app is cached in the browser and data travels on its own.

Folder: `09-offline-first/`

<details>
<summary>New · Offline-first · JWT</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (API consumption)
    - Middlewares (Logger, Recover, Auth)
    - Migrations
    - password hashing (argon2)
    - cache-aside
      - manual TTL (map + lazy expiration)
  - Nginx (dist/ + /api)
  - Anubis
  - Networks isolation
  - Dev Container
- Client (feature-based)
  - React & Vite
  - 5 apis (sales, products, ingredients, recipes, inventory)
  - **Admin subdomain, 3 apis (reports, suppliers, data)**
  - API client (single fetch wrapper, **mutations choke point**)
  - **offline-first**
    - **Service Worker**
    - **Cache API**
    - **navigator.onLine**
    - **online/offline events**
    - **storage persistence**
- Security:
  - mkcert
  - JWTs
    - **stateless auth**
    - **short-lived access token**
    - **rotating refresh token in signed cookie**
  - signed cookie (HMAC)
  - **offline session persistence**
- Testing:
  - test.hurl
  - go test (server)
  - Vitest (client)
  - csv or xlsx import/export
- Observability:
  - log/slog
  - Prometheus (/metrics)
  - Grafana
    - datasource
    - **dashboards JSON**
      - **requests**
      - **cache hits/misses**
      - **db queries**
      - **http status codes**

</details>

![Stage 9](./assets/09-general.png)

![Subdomain](./assets/09-subdomain.png)
