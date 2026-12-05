# 🗺️ Roadmap for Learning Backend Development with Go

## Stage 1 - Routing and Handlers

Building a simple server: a single binary that listens for requests and sends responses. The goal is to understand the process that occurs between the arrival of a request and the delivery of a response.

Folder: `01-server/`

- Server (Go)
- Testing:
  - test.hurl
  - xh (HTTP client)

![Stage 01](./assets/01-general.png)

## Stage 2 - MVC, HTML Forms, and Templates

The project grows beyond a single file: logic is organized into models, controllers, and views, while responses are structured using templates.

Folder: `02-server-client/`

- Server (Go)
- Client (views)
- Testing:
  - test.hurl
  - xh (HTTP client)

![Stage 02](./assets/02-general.png)

## Stage 3 - JSON API, Middlewares, and Consumption via `fetch`

The server moves beyond simply rendering pages; it exposes a JSON-based API using the five standard HTTP verbs, which the browser consumes via `fetch`.

Folder: `03-api-json/`

<details>
<summary>New · JSON · Middlewares</summary>

- Server (Go)
  - **JSON (consumo de APIs)**
  - **Middlewares (Logger, Recover)**
- Client (views)
- Testing:
  - test.hurl
  - xh (HTTP client)

</details>

![Stage 03](./assets/03-general.png)

## Stage 4 - PostgreSQL, Podman Networking, and Migrations

Data persists across restarts: the server is containerized, a database is introduced, and the containers are configured to communicate with one another.

Folder: `04-podman-postgres/`

<details>
<summary>New · Postgres · Compose</summary>

- Client (views)
- **Podman Compose:**
  - **PostgreSQL**
  - Server (Go)
    - JSON (consumo de APIs)
    - Middlewares (Logger, Recover)
    - **Migrations**
- Testing:
  - test.hurl
  - xh (HTTP client)

</details>

![Stage 04](./assets/04-general.png)

## Stage 5 - React and Nginx

The client shifts to React, and the stack gains a new service: Nginx is introduced as a gateway. In the development environment, Vite runs on the host and proxies requests to the API; in the production-like stack, Nginx serves the built `dist/` directory.

Folder: `05-react-compose/`

<details>
<summary>New · React · Nginx</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (consumo de APIs)
    - Middlewares (Logger, Recover)
    - Migrations
  - **Nginx (dist/ + /api)**
    - **Client (layer-based)**
      - **React & Vite**
      - **1 api (products)**
- Testing:
  - test.hurl
  - xh (HTTP client)
- **Observability:**
  - **log/slog**

</details>

![Stage 05](./assets/05-general.png)

## Stage 6 - Local HTTPS and Anubis.

The browser trusts the local certificate, and bots are presented with a proof-of-work challenge before they can access the application.

Folder: `06-https-anubis/`

<details>
<summary>New · HTTPS · Anubis</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (consumo de APIs)
    - Middlewares (Logger, Recover)
    - Migrations
  - Nginx (dist/ + /api)
  - **Anubis**
  - **Networks**
- **Client (feature-based)**
  - React & Vite
  - **2 apis (products, sales)**
- **Security:**
  - **mkcert**
- Testing:
  - test.hurl
  - **go test (server)**
  - **Vitest (client)**
- Observability:
  - log/slog
  - **testing code**

</details>

![Stage 06](./assets/06-general.png)

![Anubis](./assets/06-anubis.png)

## Stage 7 — Auth: sessions and passwords

A user logs into the app and remains authenticated: password hashing, server-side sessions, and signed cookies.

Folder: `07-auth/`

<details>
<summary>New · Auth · Testing</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (consumo de APIs)
    - Middlewares (Logger, Recover, **Auth**)
    - Migrations
    - **password hashing (argon2)**
  - Nginx (dist/ + /api)
  - Anubis
  - Networks
  - **Dev Container**
- Client (feature-based)
  - React & Vite
  - 2 apis (products, sales)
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
  - testing code
  - **Prometheus (/metrics)**

</details>

![Stage 7](./assets/07-general.png)

![Prometheus](./assets/07-prometheus.png)

## Fase 8 - Cache-Aside en memoria

Data that is read is often stored in the process's memory and invalidated precisely when it is updated—allowing for quick lookups without placing a burden on the database.

Folder: `08-cache-aside/`

<details open>
<summary>New · Cache-aside · Signed cookie</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (consumo de APIs)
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
- Security:
  - mkcert
  - server-side sessions
    - opaque token
    - session cookie (httpOnly, Secure, absolute expiry)
      - **signed cookie (HMAC)**
- Observability:
  - log/slog
  - testing code
  - Prometheus (/metrics)
  - **Grafana**
    - **datasource**

</details>

![Stage 8](./assets/08-general.png)

![Grafana](./assets/08-grafana.png)
