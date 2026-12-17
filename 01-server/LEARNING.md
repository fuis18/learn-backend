# 01-server — Learning

## Domains / topics

- **The HTTP request/response cycle** — what happens between a request arriving and a response being delivered (connection, request line, headers, handler, status, body).
- **`net/http` server** — `http.HandleFunc`, `http.ListenAndServe`, and how Go's default mux maps a path to a handler function.
- **Handlers** — the `func(w http.ResponseWriter, r *http.Request)` signature: writing the status, headers and body.
- **Routes** — `GET /` vs `GET /health` and why a health check endpoint exists.
- **Status codes** — `200 OK` for a normal response and the role of `Content-Type`.
- **Testing HTTP from the CLI** — `hurl` (declarative file-based tests) and `xh` (interactive requests) as the first test layer.

## Project questions

1. What exactly happens, step by step, from `curl http://localhost:8080/` to the bytes you see on screen?
2. Why does Go's default mux match `/health` exactly but treat `/` as a prefix?
3. What is the difference between `w.Write(...)` and explicitly calling `w.WriteHeader(...)` — when is the status line actually sent?
4. Why does `/health` exist if the app has no users yet — who consumes it?
5. What happens if a handler panics — what does the client receive?
6. Why start with `hurl`/`xh` instead of writing unit tests for handlers?
7. What does `Content-Type: text/plain` change compared to not setting it at all?
8. What is the difference between `go run .` and building a binary — which one do you ship?
