# 09-offline-first — Learning

## Domains / topics

- **Offline-first design** — the client keeps working without connectivity and synchronizes when the network returns. "No connectivity" is not only a dead network: with nginx (or vite's proxy) in front, a stopped backend still gets an answer — 502/500 from the proxy — so the client treats `500/502/503/504` (`isGatewayFailure`) exactly like a rejected `fetch`: the network never produced a real verdict, and the saved copy speaks instead.
- **Service Worker + Cache API, written by hand** — `frontend/src/sw/` is built as the LAST step of `pnpm build` (`vite.config.sw.ts`), which injects the precache manifest of `dist/` and a content hash of it as the shell-cache version. Strategies: navigations network-first with the precached `index.html` as offline fallback; same-origin assets cache-first (filenames are content-hashed, so a hit is byte-identical); `GET /api/*` network-first with the saved `200` as fallback (and the same fallback when the answer is a gateway failure `500/502/503/504` — the proxy could not reach the backend, so it is not an answer), marked `X-API-Source: cache`; `/api/health`, every write and cross-origin requests pass through untouched. `install` precaches into `shell-<hash>`, `activate` drops older shells — never `api-data`, and never with `skipWaiting()` (a mid-session swap would pull lazy chunks from under a live tab). The decision logic is pure functions (`routes.ts`, `strategies.ts`) unit-tested without a worker; the whole flow is verified end-to-end in a real browser.
- **Fail-fast offline at a single choke point** — every write goes through `apiMutation()`, which rejects in 0 ms with `ApiError kind:"offline"` when `navigator.onLine === false`. `onLine` only NEGATES: it can say "online" while the network is dead, so when it says "online" the `fetch` inside `apiFetch` is the source of truth. Because there is exactly one function, phase 10's outbox can wrap it without touching a single component.
- **A bootstrap that never lies about the session** — the refresh outcome is three-valued (`ok` / `expired` / `failed`). When the bootstrap refresh cannot reach the network the SPA does NOT throw and does NOT declare the session dead: it continues to `GET /auth/me`, which the Service Worker answers from the cache — that is what makes an offline reload land inside the app instead of on a retry screen or `/login`. A `401` after such a refresh is flagged `unverified`: no `auth:unauthorized`, no `markNoSession`, the guard shows its retry button and the retry decides for real. A refresh that answers HTML keeps the previous behavior (surface the failure, retry); a gateway failure (`500/502/503/504`, i.e. the backend container is down behind the proxy) is classified as a network failure, so the bootstrap continues to `/auth/me` instead of surfacing an error the user cannot act on.
- **Saved data announces itself** — the SW marks cached answers with `X-API-Source: cache`; `api.ts` reports the source in the `api:response` event and `StaleDataBanner` shows "Showing saved data" until a real network answer arrives. `api:reachable` fires only for network answers: a Cache API response proves nothing about connectivity — the `/api/health` heartbeat owns that verdict, which is also why it is never cached.
- **Pending: outbox + IndexedDB (nivel 2)** — offline mutations are rejected, not queued. The agreed next level is an outbox in `IndexedDB` that records writes at the choke point and replays them when the network returns (with conflict handling). This phase stops deliberately at fail-fast writes + cached reads.
- **In-process cache-aside (map + manual TTL)** — same contract as phase 8 (`platform/cache`): a typed `Cache[V]` per catalog (`unit`, `ingredient`, `inventory`, `product`, `recipe`), lists and rows registered under one name, reads `Get` → miss → repository → `Set`, writes `Clear()` plus cross-catalog `cache.Invalidate(...)` (catalog-wide, never per key), lazy expiration from `CACHE_TTL` (default `30s`), hit/miss metrics by `catalog`, and `cache_invalidations_total` (once per catalog, not per store) plus a `cache invalidated` log line on every drop, so a miss and an invalidation are two distinguishable reasons a read went to the database. What this phase adds on top of phase 8: the `admin`/suppliers writes (offer changes, supplier deletes) also drop `inventory`, `recipe` and `product`, because an offer price feeds the `ingredient_unit_prices` view every recipe cost and product price reads.
- **What is not worth caching** — the registry's product lookups (`?code=`, `?name=`, `?like=`) skip the cache entirely and go straight to the repository: each keystroke or scan builds a fresh key that is written once and never read again, so caching them only pollutes the store and drags the hit ratio down (the lazy expiration never reaches those entries either, since nothing reads them back). Only the unfiltered list — one stable key — is memoized. Point reads on indexed columns are cheap enough to always run; the cache is for reads that repeat.
- **Stateless JWT auth** — HS256 access token (15 min) in memory only, sent as `Authorization: Bearer`, verified without a DB lookup.
- **Rotating refresh tokens** — opaque refresh token in an HttpOnly cookie, HMAC-signed, rotated atomically on `/refresh` with reuse detection (`401`).
- **Host-only cookies** — no `Domain` attribute: `localhost` and `admin.localhost` keep independent sessions (public-suffix rules).
- **Admin subdomain** — a second host (`admin.localhost`) for `sale-reports` and `suppliers` under `/api/admin/*`, sharing the same SPA shell and auth flow.
- **Pricing model** — ingredient price derived from supplier offers through the `ingredient_unit_prices` view; recipe lines and `products.price` cached in the same transaction (`platform/price`, `platform/cost`); reads never aggregate.
- **Stock in transactions** — sales consume `ingredients.stock` atomically, impossible sales are rejected with `409`, deleting a sale refunds the stock (`platform/stock`).
- **A cache the database maintains itself** — `products.stock` is a derived column maintained by a view (`product_stock`) plus 6 **statement-level triggers** inside PostgreSQL on every write to ingredients, units, recipes, recipe steps or bundle lines. Writes that bypass the API cannot leave it stale, and nothing refreshes `products` itself — that keeps the trigger from recursing.
- **One formula, two paths** — `platform/stock.Demand()` (what a sale reserves) and the `product_stock` view (what a reader sees) must compute the same per-portion need: a recipe line in a bundle counts portions (`quantity / serving_size`), subrecipes expand recursively, and every quantity converts through `units.base_multiplier` behind a unit-type guard.
- **Read-only by construction** — a derived value is never accepted in a request body: `stock` is an unknown field for create, PATCH and import, so no client can overwrite what the triggers compute.
- **All-or-nothing bulk import** — `POST /api/<feature>` with top-level `{"values":[...]}` imports a whole batch (products, ingredients, recipes and suppliers) in one request; the backend validates rows, duplicates, references and clashes before writing anything, so one bad row rejects the file with `row N: …` rather than importing half of it.
- **Unit conversion** — stock added in any compatible unit is converted to the ingredient's own unit (2 kg → 2000 g).
- **Purchase quote** — `GET /api/inventory/quote` compares suppliers by packages needed, total price, leftovers and a score.
- **Schema evolution in place** — migrations edited directly instead of adding `ALTER`s, requiring `down -v` to rebuild volumes.

## Project questions

1. Why keep the access token in memory (Zustand) instead of `localStorage` — what is the trade-off?
2. What does "stateless" mean for the backend on each request, and what does it cost you in revocation?
3. Why rotate the refresh token on every use, and what does reuse detection (`401` on the old token) protect against?
4. Why is the refresh cookie scoped to `/api/auth` and host-only instead of `.localhost`?
5. What breaks if a sale's stock deduction runs in a different transaction than the sale insert?
6. How does the `ingredient_unit_prices` view let a recipe be priced regardless of package size?
7. Why do reads "never aggregate" — what problem does writing `products.price` in the same transaction solve?
8. What is the difference between the quote's total price and its score, and why include leftovers?
9. Why does deleting a sale have to touch the stock, and what happens if it does not?
10. What is the risk of editing applied migration files instead of adding new `ALTER` migrations?
11. When is `409 Conflict` the right response instead of `422` or `400` (e.g. a sale the stock cannot cover)?
12. Why does `products.price` get refreshed by Go inside the write transaction while `products.stock` is refreshed by triggers in the database — what does each approach buy?
13. Why is there no trigger on `products` itself, and what would break if there were one?
14. Why are the six triggers statement-level instead of row-level?
15. Why must `Demand()` and the `product_stock` view stay formula-identical? Describe the bug if they drift apart.
16. Why is `stock` rejected as an unknown field instead of silently ignored on create/PATCH/import?
17. Why does the bulk import validate every row before writing any row at all?
18. Why does the view `FLOOR` the derived stock instead of letting the `INTEGER` column round it — what would a raw value of 12.5 become each way, and where do the fractional amounts stay visible?
19. Why does the Service Worker cache only `200` answers? Describe the offline bug caused by a cached `404` or `500`.
20. Why is `GET /api/health` excluded from every caching strategy — what would the connectivity banner claim while the backend is down?
21. Why no `skipWaiting()`? What breaks in a live tab when a new deploy swaps the worker mid-session?
22. `navigator.onLine` can be `true` with a dead network — why is it safe only to NEGATE, and what is the source of truth when it says "online"?
23. Why must every write go through the single `apiMutation()` choke point — what does the future outbox gain from that?
24. When the bootstrap refresh fails with a network error, why continue to `/auth/me` instead of throwing — and why is a `401` after it "unverified" rather than "session dead"?
25. Why does the Service Worker strip `Set-Cookie` from the answers it stores?
26. Why does `api:reachable` fire only for network answers, while an `X-API-Source: cache` answer fires no connectivity event at all?
27. Why is the `api-data` cache kept across deploys but cleared on every login/logout — what is it keyed by, and whose data is it?
28. Why are static assets served cache-first while API reads are network-first? (Think content hashes vs. freshness.)
29. What is the difference between `ConnectionBanner` and `StaleDataBanner` — which one answers "is the server up", and which one answers "where did this data come from"? When can both show at the same time?
30. Why do the registry's `?code=`/`?name=`/`?like=` lookups bypass the cache while the whole product list does not? What would happen to the hit ratio if every keystroke cached its own key, and why does lazy expiration never clean those entries up?
