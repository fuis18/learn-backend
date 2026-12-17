# 02-server-client — Learning

## Domains / topics

- **MVC organization** — `models/` (data + store), `controllers/` (handlers), `views/` (HTML templates) instead of a single `main.go`.
- **`html/template`** — server-side rendering: templates, `{{.Field}}`, layout/partial composition, and auto-escaping.
- **HTML forms** — `r.ParseForm`, reading `r.FormValue`, and processing `POST` submissions in a handler.
- **In-memory store** — a Go struct/slice as a model with methods, and why data disappears on restart.
- **Server-rendered pages** — the server returns complete HTML; the browser does no data fetching yet.
- **Routing with multiple controllers** — registering several routes from different packages and the import-cycle risks.
- **PRG pattern (implicit)** — responding to a form `POST` with a redirect so refreshing does not resubmit.

## Project questions

1. What problem does MVC solve at this size of project — what would the alternative single-file version look like as it grows?
2. Why must HTML templates be parsed once at startup instead of on every request?
3. How does `html/template` prevent XSS when you render a product name containing `<script>`?
4. What is the difference between `r.FormValue` and `r.PostFormValue` — where does each read from?
5. Why respond to a form submission with a `303 See Other` instead of rendering the new page directly?
6. Where does the model's data live, and what must change (PostgreSQL) to survive a restart?
7. Why split `controllers/products.go` from `controllers/pages.go` — what belongs to each?
8. What breaks if two requests write to the in-memory slice at the same time — what Go construct prevents it?
