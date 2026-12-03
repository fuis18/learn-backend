# Backend conventions

## handler → service → repository

Every feature is a vertical slice of three files, wired in one direction:

```
handler  →  service  →  repository  →  PostgreSQL
```

| Layer           | Knows                                         | Never sees                       |
| --------------- | --------------------------------------------- | -------------------------------- |
| `handler.go`    | `net/http`, `httpx`, its `Service`            | SQL, pgx, pgconn, business rules |
| `service.go`    | business rules, `apperr`, `logger`, `metrics` | `net/http`, pgx                  |
| `repository.go` | pgx, SQL, pgconn, `apperr`                    | `net/http`                       |

The boundary is the import block: a service never receives an `*http.Request`, and a repository never writes a status code.

## Layout

```
backend/
├── main.go                       # composition root, the only place that wires slices
└── internal/
    ├── features/                 # vertical slices, one folder per feature
    │   ├── auth/                 # user/session (model · password · session · repository · service · handler)
    │   ├── product/              # product.go (model) · repository · service · handler
    │   ├── sales/                # sales.go (model)   · repository · service · handler
    │   └── health/               #                     repository · service · handler
    └── platform/                 # cross-cutting, shared by every slice
        ├── apperr/               # error contract (kinds → status codes)
        ├── httpx/                # JSON in/out, {id}, error → response
        ├── logger/  db/  metrics/  middleware/
```

`internal/` keeps the packages private to this module. `features/` is
what the API is made of; `platform/` is what every feature stands on.

## The rules

1. **Wiring lives in `main.go`.** Slices are built bottom-up —
   `product.NewHandler(product.NewService(product.NewRepository(db.Pool)))` —
   so nothing else constructs a dependency.
2. **Handlers translate requests, that's all.** They read the query string,
   path parameter and body, call the service with `r.Context()` and write
   through `httpx`. `httpx.WriteError` is the single place that maps an error
   to a status code; no handler ever calls `w.WriteHeader` with an error code.
3. **Services own the rules — including their order.** Validation order is
   part of the API contract (`test.hurl` asserts it), so it stays in one
   place. Services report failure as `*apperr.Error`: `Invalid` → 400,
   `Unauthorized` → 401, `NotFound` → 404, `Conflict` → 409, `Internal` → 500.
4. **Services own the side effects of success.** Audit lines
   (`logger.From(ctx)`) and business metrics (`products_created_total`,
   `sales_created_total`) fire only after the repository really committed.
5. **Repositories own SQL and transactions.** They translate PostgreSQL
   signals into `apperr` (`23505` → conflict, `23503` → conflict,
   `ErrNoRows` → not found), keep the dynamic `WHERE`/`SET` builders and own
   the `CreateSale` transaction. Raw pg errors are wrapped as
   `apperr.Internal(op, err)`: the cause is logged, never serialized.
6. **Context flows, requests don't.** `r.Context()` is passed down as a
   `context.Context`; it carries the request-scoped logger, so every line in
   any layer is tagged with `request_id`.
