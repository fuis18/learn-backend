# 🗺️ Roadmap for Learning Backend Development with Go

## Stage 1 - Routing and Handlers

Building a simple server: a single binary that listens for requests and sends responses. The goal is to understand the process that occurs between the arrival of a request and the delivery of a response.

Folder: `01-server/`

- Server (Go)

![Stage 01](./assets/01-general.png)

## Stage 2 - MVC, HTML Forms, and Templates

The project grows beyond a single file: logic is organized into models, controllers, and views, while responses are structured using templates.

Folder: `02-server-client/`

- Server (Go)
- Client (views)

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
- Observability:
  - log/slog

</details>

![Stage 06](./assets/06-general.png)

![Anubis](./assets/06-anubis.png)

## Stage 7 — Auth: sessions and passwords

A user logs into the app and remains authenticated: password hashing, server-side sessions, and signed cookies.

Folder: `07-auth/`

<details open>
<summary>New · Auth · Testing</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (consumo de APIs)
    - Middlewares (Logger, Recover, **Auth**)
    - Migrations
    - **hashing (argon2)**
  - Nginx (dist/ + /api)
  - Anubis
  - Networks
  - **Dev Container**
- Client (feature-based)
  - React & Vite
  - 2 apis (products, sales)
- Security:
  - mkcert
  - **testing code**
  - **sesiones server-side**
  - **cookies firmadas**
- Observability:
  - log/slog
  - **Prometheus (/metrics)**

</details>

![Stage 7](./assets/07-general.png)

![Prometheus](./assets/07-prometheus.png)
