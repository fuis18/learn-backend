# 🗺️ Roadmap para aprender Backend con Go

## Fase 1 - Enrutamiento y handlers

Construcción de un servidor simple: un solo binario que escucha y responde. El objetivo es entender qué pasa entre que llega una petición y sale la respuesta.

Carpeta: `01-server/`

- **Server (Go)**

![Fase 01](./assets/01-general.png)

## Fase 2 - MVC, formularios HTML y plantillas

El proyecto ya no cabe en un archivo: la lógica se organiza en models, controllers y views, y las respuestas ganan estructura gracias a las plantillas.

Carpeta: `02-server-client/`

- Server (Go)
- **Client (views)**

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

</details>

![Stage 03](./assets/03-general.png)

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

</details>

![Stage 04](./assets/04-general.png)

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
- **Observability:**
  - **log/slog**

</details>

![Stage 05](./assets/05-general.png)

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

## Fase 7 — Auth: sesiones y contraseñas

Alguien entra a la app y se queda identificado: hashing de contraseñas, sesiones en el server y cookies firmadas.

Carpeta: `07-auth/`

<details open>
<summary>Lo nuevo · Auth · Testing</summary>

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
  - **sesiones server-side**
  - **cookies firmadas**
- Observability:
  - log/slog
  - **testing code**
  - **Prometheus (/metrics)**

</details>

![Fase 7](./assets/07-general.png)

![Prometheus](./assets/07-prometheus.png)
