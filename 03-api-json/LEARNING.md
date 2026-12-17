# 03-api-json — Learning

## Domains / topics

- **JSON APIs** — `json.NewEncoder(w).Encode(...)` and `json.NewDecoder(r.Body).Decode(...)` instead of templates.
- **The five HTTP verbs** — `GET`, `POST`, `PATCH`, `PUT`, `DELETE` and their semantics (read, create, partial update, full replace, delete).
- **Status codes as a contract** — `200`, `201` + `Location`, `204`, `400`, `404`, `500` and when each one is correct.
- **Request validation** — unknown JSON fields (`DisallowUnknownFields`), non-numeric ids, empty bodies → `400`.
- **Middlewares** — `middleware/middleware.go`: a logger wrapping every request and a recover middleware turning panics into `500`.
- **Handler chaining** — `func(http.Handler) http.Handler` and how `mux.Handle("/api/products", logger(recover(router)))` composes.
- **Consuming an API with `fetch`** — the browser client calling `/api/*`, parsing JSON and rendering it.
- **`Content-Type: application/json`** — request and response headers that define the payload format.

## Project questions

1. What is the practical difference between `PATCH` and `PUT` — which fields does each one touch?
2. Why does a malformed id (`/api/products/abc`) return `400` while a missing product returns `404`?
3. What does `201 Created` + `Location` tell a client that `200 OK` does not?
4. Why is `204 No Content` used for `DELETE` instead of returning the deleted object as JSON?
5. How does a middleware get access to the status code a handler wrote, if `ResponseWriter` only exposes `Write`?
6. What must the recover middleware do so the client still gets a `500` instead of a dropped connection?
7. In what order do middlewares execute for a request — and why does the order matter?
8. What happens in the browser when the server returns HTML instead of JSON to a `fetch` call?
9. Why validate unknown fields (`nme` vs `name`) — what bug class does that catch?
