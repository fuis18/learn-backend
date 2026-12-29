# 08-cache-aside — Learning

## Domains / topics

- **Cache-aside / read-through caching** — expensive derivations are stored instead of computed on every read.
- **In-process cache-aside (map + manual TTL)** — `platform/cache`: a typed `Cache[V]` per catalog (`unit`, `ingredient`, `inventory`, `product`, `recipe`), each catalog with two stores (whole lists under `list:…` keys, single rows under `id:N`) registered under one name so `Invalidate("catalog")` drops both. Reads: `Get` first, on a miss the repository hits the database and `Set` fills the entry. Writes: `Clear()` on the catalog plus `cache.Invalidate(...)` on the catalogs a write can stale — invalidation is **catalog-wide, never per key**, because the set of affected filter combinations is unknowable. Expiration is **lazy**: no background goroutine and no eviction sweep, an overdue entry is dropped when it is read. The TTL comes from `CACHE_TTL` (default `30s`; an invalid value keeps the default instead of failing the boot). Every lookup records `cache_hits_total`/`cache_misses_total` by `catalog`, so the hit ratio is one division away; every drop records `cache_invalidations_total` (once per catalog, not per store) and a `cache invalidated` log line, so a miss and an invalidation are two distinguishable reasons a read went to the database.
- **What is not worth caching** — the registry's product lookups (`?code=`, `?name=`, `?like=`) skip the cache entirely and go straight to the repository: each keystroke or scan builds a fresh key that is written once and never read again, so caching them only pollutes the store and drags the hit ratio down (the lazy expiration never reaches those entries either, since nothing reads them back). Only the unfiltered list — one stable key — is memoized. Point reads on indexed columns are cheap enough to always run; the cache is for reads that repeat.
- **Two caches, two owners** — the in-process cache memoizes *reads* (a value at most `CACHE_TTL` old between invalidations); the write-through columns below keep the *data itself* always current because the write recomputes them. One avoids re-running a query, the other avoids re-aggregating at all.
- **Write-through invalidation (no TTL)** — the cache lives in PostgreSQL as denormalized columns (`recipes.total_price`, `products.price`); every write that can stale them recalculates them **inside the same transaction** — reads never aggregate, and there is nothing to expire.
- **A cache the database maintains itself** — `products.stock` is the third derived column, but instead of Go code refreshing it, a view (`product_stock`) plus 6 **statement-level triggers** recompute it inside PostgreSQL on every write to ingredients, units, recipes, recipe steps or bundle lines. Writes that bypass the API cannot leave it stale, and nothing refreshes `products` itself — that is exactly what keeps the trigger from recursing.
- **One formula, two paths** — `platform/stock.Demand()` (what a sale reserves) and the `product_stock` view (what a reader sees) must compute the same per-portion need: a recipe line in a bundle counts portions (`quantity / serving_size`), subrecipes expand recursively, and every quantity converts through `units.base_multiplier` behind a unit-type guard. If the two ever disagreed, sales would be accepted that should `409` — or refused when there was stock.
- **Read-only by construction** — a derived value is never accepted in a request body: `stock` is an unknown field for create, PATCH and import, so no client can overwrite what the triggers compute.
- **All-or-nothing bulk import** — `POST /api/products` (body `{"values":[…]}`) validates the whole batch (rows, duplicate codes, name clashes, references) before writing anything: one bad row rejects the file with `row N: …` rather than importing half of it.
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
11. Why does the cache invalidate the whole catalog instead of the exact key a write changed? What would break if the list keys (every filter combination) were enumerated instead?
12. When is the TTL enough and when must you invalidate at the write? Describe the failure mode of each choice.
13. Why does an invalid `CACHE_TTL` keep the default instead of refusing to boot, and what is the trade-off?
11. Why does `products.price` get refreshed by Go inside the write transaction while `products.stock` is refreshed by triggers in the database — what does each approach buy?
12. Why is there no trigger on `products` itself, and what would break if there were one?
13. Why are the six triggers statement-level instead of row-level?
14. Why must `Demand()` and the `product_stock` view stay formula-identical? Describe the bug if they drift apart.
15. Why is `stock` rejected as an unknown field instead of silently ignored on create/PATCH/import?
16. Why does the bulk import validate every row before writing any row at all?
17. Why does the view `FLOOR` the derived stock instead of letting the `INTEGER` column round it — what would a raw value of 12.5 become each way, and where do the fractional amounts stay visible?
18. Why do the registry's `?code=`/`?name=`/`?like=` lookups bypass the cache while the whole product list does not? What would happen to the hit ratio if every keystroke cached its own key, and why does lazy expiration never clean those entries up?
