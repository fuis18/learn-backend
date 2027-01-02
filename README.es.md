# 🗺️ Roadmap para aprender Backend con Go

## Fase 1 - Enrutamiento y handlers

Construcción de un servidor simple: un solo binario que escucha y responde. El objetivo es entender qué pasa entre que llega una petición y sale la respuesta.

Carpeta: `01-server/`

- **Server (Go)**
- **Testing:**
  - **test.hurl**
  - **xh (HTTP client)**

![Fase 01](./assets/01-general.png)

## Fase 2 - MVC, formularios HTML y plantillas

El proyecto ya no cabe en un archivo: la lógica se organiza en models, controllers y views, y las respuestas ganan estructura gracias a las plantillas.

Carpeta: `02-server-client/`

- Server (Go)
- **Client (views)**
- Testing:
  - test.hurl
  - xh (HTTP client)
  - **go test (server)**

![Fase 02](./assets/02-general.png)

## Fase 3 - API JSON, middlewares y consumo con fetch

El servidor deja de solo pintar páginas: expone una API que habla JSON con los cinco verbos, y el navegador la consume con fetch.

Carpeta: `03-api-json/`

<details>
<summary>JSON · Middlewares</summary>

- Server (Go)
  - **JSON (consumo de APIs)**
  - **Middlewares (Logger, Recover)**
- Client (views)
- Testing:
  - test.hurl
  - xh (HTTP client)
  - go test (server)

</details>

![Fase 03](./assets/03-general.png)

## Fase 4 - PostgreSQL, redes en Podman y migraciones

El dato sobrevive al reinicio: el server se contenedoriza, una base de datos entra en escena y los contenedores aprenden a hablar entre sí.

Carpeta: `04-podman-postgres/`

<details>
<summary>Lo nuevo · Postgres · Compose</summary>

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
  - go test (server)

</details>

![Fase 04](./assets/04-general.png)

## Fase 5 - React y Nginx

El cliente da el salto a React y el stack gana un nuevo servicio: Nginx entra como puerta de entrada. En desarrollo, Vite corre en el host con proxy a la api; en el stack, Nginx sirve el `dist/` construido.

Carpeta: `05-react-compose/`

<details>
<summary>Lo nuevo · React · Nginx</summary>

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
  - go test (server)
- **Observability:**
  - **log/slog**

</details>

![Fase 05](./assets/05-general.png)

## Fase 6 - HTTPS local y Anubis

El navegador confía en el certificado local y los bots se encuentran con un challenge de trabajo antes de tocar la app.

Carpeta: `06-https-anubis/`

<details>
<summary>Lo nuevo · HTTPS · Anubis</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (consumo de APIs)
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

![Fase 06](./assets/06-general.png)

![Anubis](./assets/06-anubis.png)

## Fase 7 — Auth: sesiones y contraseñas

El server no recuerda a nadie: cada request llega como un desconocido. Con el login, alguien entra a la app y se queda identificado en todas las visitas siguientes.

Carpeta: `07-auth/`

<details>
<summary>Lo nuevo · Auth · Sessions · Testing</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (consumo de APIs)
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

![Fase 7](./assets/07-general.png)

![Prometheus](./assets/07-prometheus.png)

## Fase 8 - Cache-Aside en memoria

Lo que se lee muchas veces se guarda en la memoria del proceso y se invalida justo donde se escribe: consultar rápido sin castigar a la base de datos.

Carpeta: `08-cache-aside/`

<details open>
<summary>Lo nuevo · Cache-aside · Signed cookie</summary>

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

![Fase 8](./assets/08-general.png)

![Grafana](./assets/08-grafana.png)

## Fase 9 - Offline-First en el navegador

La conexión desaparece y el cliente sigue vivo: la app se cachea en el navegador y los datos viajan por su cuenta.

Carpeta: `09-offline-first/`

<details>
<summary>Lo nuevo · Offline-first · JWT</summary>

- Podman Compose:
  - PostgreSQL
  - Server (Go)
    - JSON (consumo de APIs)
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
