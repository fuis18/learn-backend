# 08-cache-aside — Learning

## Domains / topics

- **Cache-aside / read-through caching** — expensive derivations are stored instead of computed on every read.
- **Write-through invalidation (no TTL)** — the cache lives in PostgreSQL as denormalized columns (`recipes.total_price`, `products.price`); every write that can stale them recalculates them **inside the same transaction** — reads never aggregate, and there is nothing to expire.
- **Recursive recalculation** — `AffectedCTE` expands affected seeds through the reverse subrecipe graph (path-array cycle guard) so only touched rows are updated.
- **Signed cookies (HMAC)** — the session cookie now carries an HMAC signature so forged values are rejected before any database lookup.
- **New domain resources** — `units`, `ingredients`, `inventory`, `recipes`, `product_items` (5 APIs in the client).
- **Responsive UI** — the client adapts layouts to small screens (Tailwind breakpoints).
- **Grafana** — provisioned Prometheus datasource, dashboards stored in a volume, bound to loopback.
- **Metrics catalog** — one `metrics.go` declaring HTTP (RED), business, DB-pool and runtime metrics, with PromQL examples.
- **Dev/prod parity** — same stack via `compose.yaml` + `compose.dev.yaml` overlays with separate data volumes.

## Project questions

1. Who refreshes the cache in this design — the read path or the write path?
2. Why must `total_price`/`price` be recalculated inside the same transaction instead of after commit or on the next read?
3. Why does the recursive cost calculation use raw ingredient prices instead of the already-cached child recipe totals?
4. What failure mode appears if you cache a derived value but never recalculate it when the source rows change?
5. Why sign the session cookie with HMAC if the token is already opaque and random?
6. What can an attacker do with an unsigned cookie that they cannot do with an HMAC-signed one?
7. Why does the metric label use the route template instead of the real path, and what is "cardinality explosion"?
8. What is the difference between `increase(products_created_total[1h])` and a gauge?
9. Why are Prometheus and Grafana bound to `127.0.0.1` while the app is publicly reachable?
10. What does `down -v` destroy that a plain `down` keeps — including Grafana dashboards?
