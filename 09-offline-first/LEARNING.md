# 09-offline-first — Learning

## Domains / topics

- **Offline-first design** — the client keeps working without connectivity and synchronizes when the network returns.
- **Stateless JWT auth** — HS256 access token (15 min) in memory only, sent as `Authorization: Bearer`, verified without a DB lookup.
- **Rotating refresh tokens** — opaque refresh token in an HttpOnly cookie, HMAC-signed, rotated atomically on `/refresh` with reuse detection (`401`).
- **Host-only cookies** — no `Domain` attribute: `localhost` and `admin.localhost` keep independent sessions (public-suffix rules).
- **Admin subdomain** — a second host (`admin.localhost`) for `sale-reports` and `suppliers` under `/api/admin/*`, sharing the same SPA shell and auth flow.
- **Pricing model** — ingredient price derived from supplier offers through the `ingredient_unit_prices` view; recipe lines and `products.price` cached in the same transaction (`platform/price`, `platform/cost`); reads never aggregate.
- **Stock in transactions** — sales consume `ingredients.stock` atomically, impossible sales are rejected with `409`, deleting a sale refunds the stock (`platform/stock`).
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
