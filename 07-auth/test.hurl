# ==============================================================================
# https-anubis - Phase 7 (fase 7) API test suite
# ==============================================================================
# Run all tests (backend must be reachable at https://localhost):
#
#     hurl --test test.hurl
#
# If the local TLS certificate is self-signed (not trusted by the system),
# add --insecure:
#
#     hurl --test --insecure test.hurl
#
# - The suite is sequential: it registers a throwaway account with a random
#   email, seeds its own data (products named "HURL Test ...") and deletes the
#   products/sales it created at the end, so it can be run again. A fresh
#   database is recommended (test accounts accumulate otherwise).
# - If a run is interrupted halfway, delete the leftover "HURL Test ..."
#   products before running again (seeding would get a 409).
# - The X-Request-ID assertions expect the RequestID middleware (logger
#   integration) to be active on the backend.
# ==============================================================================

# ------------------------------------------------------------------------------
# 1. Health
# ------------------------------------------------------------------------------

# GET /health: server and PostgreSQL are up (X-Request-ID comes from the
# RequestID middleware).
GET https://localhost/health
HTTP 200
[Asserts]
header "Content-Type" startsWith "application/json"
header "X-Request-ID" matches "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"
jsonpath "$.status" == "ok"
jsonpath "$.checks.postgres.status" == "up"

# GET /api/health: same handler, aliased under /api.
GET https://localhost/api/health
HTTP 200
[Asserts]
jsonpath "$.status" == "ok"
jsonpath "$.checks.postgres.status" == "up"

# ------------------------------------------------------------------------------
# 2. Authentication - session bootstrap
# ------------------------------------------------------------------------------

# Protected endpoints reject requests that carry no session cookie.
GET https://localhost/api/products
HTTP 401
[Asserts]
jsonpath "$.error" == "authentication required"

# /api/auth/me without a cookie is 401 as well.
GET https://localhost/api/auth/me
HTTP 401
[Asserts]
jsonpath "$.error" == "authentication required"

# Unknown credentials get the same generic message as a wrong password. The
# email is random per run, so this account never exists.
POST https://localhost/api/auth/login
{
  "email": "missing-{{newUuid}}@example.com",
  "password": "hurl-password-123"
}
HTTP 401
[Asserts]
jsonpath "$.error" == "invalid email or password"

# Registration validates its payload before touching the database.
POST https://localhost/api/auth/register
{
  "username": "HURL Test User",
  "email": "hurl-{{newUuid}}@example.com",
  "password": "short"
}
HTTP 400
[Asserts]
jsonpath "$.error" == "password must be at least 8 characters"

# Registration creates the account and logs it in: the response carries the
# public user (never a hash) and an HttpOnly session cookie.
POST https://localhost/api/auth/register
{
  "username": "HURL Test User",
  "email": "hurl-{{newUuid}}@example.com",
  "password": "hurl-password-123"
}
HTTP 201
[Captures]
auth_email: jsonpath "$.email"
auth_user_id: jsonpath "$.id"
[Asserts]
jsonpath "$.username" == "HURL Test User"
jsonpath "$.email" matches "^hurl-[0-9a-f-]{36}@example\\.com$"
jsonpath "$.created_at" matches "^[0-9]{4}-[0-9]{2}-[0-9]{2}T"
jsonpath "$.password" not exists
jsonpath "$.password_hash" not exists
header "Set-Cookie" contains "session="
header "Set-Cookie" contains "HttpOnly"
header "Set-Cookie" contains "SameSite=Lax"

# That cookie now authenticates /api/auth/me.
GET https://localhost/api/auth/me
HTTP 200
[Asserts]
jsonpath "$.id" == {{auth_user_id}}
jsonpath "$.email" == "{{auth_email}}"

# The session also unlocks the protected products API.
GET https://localhost/api/products
HTTP 200
[Asserts]
jsonpath "$" isCollection

# Emails are unique, case-insensitively.
POST https://localhost/api/auth/register
{
  "username": "HURL Test Duplicate",
  "email": "{{auth_email}}",
  "password": "hurl-password-123"
}
HTTP 409
[Asserts]
jsonpath "$.error" == "email already registered"

# Logout deletes the server-side session and clears the cookie.
POST https://localhost/api/auth/logout
HTTP 204
[Asserts]
header "Set-Cookie" contains "session="
header "Set-Cookie" contains "Max-Age=0"

# Both endpoints are locked again once the session is gone.
GET https://localhost/api/auth/me
HTTP 401
[Asserts]
jsonpath "$.error" == "authentication required"

GET https://localhost/api/products
HTTP 401
[Asserts]
jsonpath "$.error" == "authentication required"

# Logging back in opens a new session for the rest of the suite.
POST https://localhost/api/auth/login
{
  "email": "{{auth_email}}",
  "password": "hurl-password-123"
}
HTTP 200
[Asserts]
jsonpath "$.id" == {{auth_user_id}}
jsonpath "$.email" == "{{auth_email}}"
header "Set-Cookie" contains "session="

GET https://localhost/api/auth/me
HTTP 200
[Asserts]
jsonpath "$.id" == {{auth_user_id}}

# ------------------------------------------------------------------------------
# 3. Products - create (seed data)
# ------------------------------------------------------------------------------

# POST without code: the backend generates it from its own sequence.
POST https://localhost/api/products
{
  "name": "HURL Test Cola",
  "price": 3.5
}
HTTP 201
[Captures]
product_a_id: jsonpath "$.id"
product_a_code: jsonpath "$.code"
[Asserts]
jsonpath "$.name" == "HURL Test Cola"
jsonpath "$.price" == 3.5
# stock defaults to 0 when not sent
jsonpath "$.stock" == 0
jsonpath "$.code" matches "^[0-9]+$"
header "Location" matches "^/api/products/[0-9]+$"

# POST with an explicit code: kept as sent (the sequence moves past it).
POST https://localhost/api/products
{
  "code": "7777",
  "name": "HURL Test Inca",
  "price": 4.0
}
HTTP 201
[Captures]
product_b_id: jsonpath "$.id"
product_b_code: jsonpath "$.code"
[Asserts]
jsonpath "$.code" == "7777"
jsonpath "$.name" == "HURL Test Inca"
jsonpath "$.price" == 4.0
header "Location" matches "^/api/products/[0-9]+$"

# price 0 is a valid boundary (the rule is price >= 0).
POST https://localhost/api/products
{
  "name": "HURL Test Zero",
  "price": 0
}
HTTP 201
[Captures]
product_zero_id: jsonpath "$.id"
[Asserts]
jsonpath "$.price" == 0

# ------------------------------------------------------------------------------
# 4. Products - create validation errors
# ------------------------------------------------------------------------------

# code with non-digits.
POST https://localhost/api/products
{"code": "12a", "name": "HURL Test Bad Code", "price": 1}
HTTP 400
[Asserts]
jsonpath "$.error" == "code must contain only digits"

# missing name.
POST https://localhost/api/products
{"code": "123", "price": 1}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

# whitespace-only name.
POST https://localhost/api/products
{"name": "   ", "price": 1}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

# negative price.
POST https://localhost/api/products
{"name": "HURL Test Bad Price", "price": -0.01}
HTTP 400
[Asserts]
jsonpath "$.error" == "price must be >= 0"

# negative stock.
POST https://localhost/api/products
{"name": "HURL Test Bad Stock", "price": 1, "stock": -1}
HTTP 400
[Asserts]
jsonpath "$.error" == "stock must be >= 0"

# duplicate name (the check is case-insensitive).
POST https://localhost/api/products
{"name": "hurl test cola", "price": 1}
HTTP 409
[Asserts]
jsonpath "$.error" == "name already exists"

# duplicate code.
POST https://localhost/api/products
{"code": "7777", "name": "HURL Test Dup Code", "price": 1}
HTTP 409
[Asserts]
jsonpath "$.error" == "code already exists"

# body that is not JSON at all.
POST https://localhost/api/products
```
this is not json
```
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# unknown field (the decoder rejects fields that are not in the model).
POST https://localhost/api/products
{
  "name": "HURL Test Unknown",
  "prize": 1
}
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# ------------------------------------------------------------------------------
# 5. Products - list and filters
# ------------------------------------------------------------------------------

# Plain list: every product, ordered by id.
GET https://localhost/api/products
HTTP 200
[Asserts]
jsonpath "$" isCollection
jsonpath "$[*].id" contains {{product_a_id}}
jsonpath "$[*].name" contains "HURL Test Inca"

# ?code=: exact match on a numeric code.
GET https://localhost/api/products?code={{product_b_code}}
HTTP 200
[Asserts]
jsonpath "$[0].name" == "HURL Test Inca"
jsonpath "$[0].code" == "{{product_b_code}}"

# ?code= rejects non-digits.
GET https://localhost/api/products?code=12a
HTTP 400
[Asserts]
jsonpath "$.error" == "code must contain only digits"

# ?name=: exact match, case-insensitive.
GET https://localhost/api/products?name=hurl%20test%20cola
HTTP 200
[Asserts]
jsonpath "$[0].id" == {{product_a_id}}
jsonpath "$[0].name" == "HURL Test Cola"

# ?like=: case-insensitive partial match, capped at 20 rows.
GET https://localhost/api/products?like=hurl
HTTP 200
[Asserts]
jsonpath "$" isCollection
jsonpath "$[*].name" contains "HURL Test Cola"
jsonpath "$[*].name" contains "HURL Test Zero"

# ------------------------------------------------------------------------------
# 6. Products - get by id
# ------------------------------------------------------------------------------

GET https://localhost/api/products/{{product_a_id}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{product_a_id}}
jsonpath "$.code" == "{{product_a_code}}"
jsonpath "$.name" == "HURL Test Cola"
jsonpath "$.price" == 3.5

# id that does not exist.
GET https://localhost/api/products/999999999
HTTP 404
[Asserts]
jsonpath "$.error" == "product not found"

# id that is not a positive integer.
GET https://localhost/api/products/abc
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

GET https://localhost/api/products/0
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

# ------------------------------------------------------------------------------
# 7. Products - partial update (PATCH)
# ------------------------------------------------------------------------------

# Update only the price: code and name come back unchanged.
PATCH https://localhost/api/products/{{product_b_id}}
{"price": 4.25}
HTTP 200
[Asserts]
jsonpath "$.price" == 4.25
jsonpath "$.code" == "7777"
jsonpath "$.name" == "HURL Test Inca"

# Update only the stock: the other fields come back unchanged.
PATCH https://localhost/api/products/{{product_b_id}}
{"stock": 10}
HTTP 200
[Asserts]
jsonpath "$.stock" == 10
jsonpath "$.price" == 4.25
jsonpath "$.code" == "7777"

# Keeping its own name is allowed (the product excludes itself from the
# duplicate-name check).
PATCH https://localhost/api/products/{{product_b_id}}
{"name": "HURL Test Inca"}
HTTP 200
[Asserts]
jsonpath "$.name" == "HURL Test Inca"

# Empty patch: nothing to update.
PATCH https://localhost/api/products/{{product_b_id}}
{}
HTTP 400
[Asserts]
jsonpath "$.error" == "no fields to update (send code, name, price and/or stock)"

# Another product already uses that name.
PATCH https://localhost/api/products/{{product_b_id}}
{"name": "HURL Test Cola"}
HTTP 409
[Asserts]
jsonpath "$.error" == "name already exists"

# Whitespace-only name.
PATCH https://localhost/api/products/{{product_b_id}}
{"name": "   "}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

# Negative price.
PATCH https://localhost/api/products/{{product_b_id}}
{"price": -1}
HTTP 400
[Asserts]
jsonpath "$.error" == "price must be >= 0"

# Code with non-digits.
PATCH https://localhost/api/products/{{product_b_id}}
{"code": "12a"}
HTTP 400
[Asserts]
jsonpath "$.error" == "code must contain only digits"

# Patching a product that does not exist.
PATCH https://localhost/api/products/999999999
{"price": 1}
HTTP 404
[Asserts]
jsonpath "$.error" == "product not found"

# ------------------------------------------------------------------------------
# 8. Sales - create
# ------------------------------------------------------------------------------

# Give product A stock to sell: creating a sale subtracts the sold quantity
# from products.stock and rejects the whole sale when it is not enough.
# (Product B already has 10 units from the stock PATCH in section 7.)
PATCH https://localhost/api/products/{{product_a_id}}
{"stock": 5}
HTTP 200
[Asserts]
jsonpath "$.stock" == 5

# The body total (999) is advisory only: the server recomputes it from the
# items, 2 x 1.5 + 3 x 0.1 = 3.3, rounded to two decimals.
POST https://localhost/api/sales
{
  "total": 999,
  "items": [
    {"product_id": {{product_a_id}}, "quantity": 2, "price": 1.5},
    {"product_id": {{product_b_id}}, "quantity": 3, "price": 0.1}
  ]
}
HTTP 201
[Captures]
sale_id: jsonpath "$.id"
[Asserts]
jsonpath "$.total" == 3.3
jsonpath "$.date" matches "^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}$"
header "Location" matches "^/api/sales/[0-9]+$"

# The sale subtracted the sold units from the stock:
# product A: 5 - 2 = 3 and product B: 10 - 3 = 7.
GET https://localhost/api/products/{{product_a_id}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 3

GET https://localhost/api/products/{{product_b_id}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 7

# ------------------------------------------------------------------------------
# 9. Sales - create validation errors
# ------------------------------------------------------------------------------

# No items at all.
POST https://localhost/api/sales
{"total": 5}
HTTP 400
[Asserts]
jsonpath "$.error" == "items must not be empty"

# product_id must be positive.
POST https://localhost/api/sales
{"items": [{"product_id": 0, "quantity": 1, "price": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "items[0].product_id must be a positive integer"

# quantity must be >= 0.
POST https://localhost/api/sales
{"items": [{"product_id": {{product_a_id}}, "quantity": -1, "price": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "items[0].quantity must be >= 0"

# price must be >= 0.
POST https://localhost/api/sales
{"items": [{"product_id": {{product_a_id}}, "quantity": 1, "price": -1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "items[0].price must be >= 0"

# The same product twice in one sale.
POST https://localhost/api/sales
{
  "items": [
    {"product_id": {{product_a_id}}, "quantity": 1, "price": 1},
    {"product_id": {{product_a_id}}, "quantity": 1, "price": 1}
  ]
}
HTTP 400
[Asserts]
jsonpath "$.error" == "items must not repeat the same product"

# A product that does not exist.
POST https://localhost/api/sales
{"items": [{"product_id": 99999999, "quantity": 1, "price": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "product 99999999 does not exist"

# Body that is not JSON at all.
POST https://localhost/api/sales
```
not json
```
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# Unknown field.
POST https://localhost/api/sales
{"total": 1, "items": [], "extra": true}
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# Not enough stock: the whole sale is rejected with 409 (product A only has
# 3 units left after the sale in section 8).
POST https://localhost/api/sales
{"items": [{"product_id": {{product_a_id}}, "quantity": 4, "price": 1.5}]}
HTTP 409
[Asserts]
jsonpath "$.error" == "insufficient stock for product 'HURL Test Cola': requested 4, available 3"

# The rejected sale left the stock untouched.
GET https://localhost/api/products/{{product_a_id}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 3

# ------------------------------------------------------------------------------
# 10. Sales - list, pagination and date/time filters
# ------------------------------------------------------------------------------

# The response carries the page plus the aggregates of the whole filtered set:
# count, total (reported sales excluded) and reportedIds.
GET https://localhost/api/sales
HTTP 200
[Asserts]
jsonpath "$.items[0].id" == {{sale_id}}
jsonpath "$.items[0].total" == 3.3
jsonpath "$.items[0].date" matches "^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}$"
jsonpath "$.count" >= 1
jsonpath "$.total" >= 0
jsonpath "$.reportedIds" isCollection

# Pagination: first page of one row, newest sale first.
GET https://localhost/api/sales?limit=1
HTTP 200
[Asserts]
jsonpath "$.items[0].id" == {{sale_id}}
jsonpath "$.count" >= 1

# Second page (may be empty, but must be a valid page).
GET https://localhost/api/sales?limit=1&offset=1
HTTP 200
[Asserts]
jsonpath "$.items" isCollection

# limit out of range or not a number.
GET https://localhost/api/sales?limit=0
HTTP 400
[Asserts]
jsonpath "$.error" == "limit must be an integer between 1 and 100"

GET https://localhost/api/sales?limit=101
HTTP 400
[Asserts]
jsonpath "$.error" == "limit must be an integer between 1 and 100"

GET https://localhost/api/sales?limit=abc
HTTP 400
[Asserts]
jsonpath "$.error" == "limit must be an integer between 1 and 100"

# Negative offset.
GET https://localhost/api/sales?offset=-1
HTTP 400
[Asserts]
jsonpath "$.error" == "offset must be a non-negative integer"

# from and to must be sent together.
GET https://localhost/api/sales?from=2000-01-01
HTTP 400
[Asserts]
jsonpath "$.error" == "from and to must be sent together"

# timeFrom and timeTo must be sent together.
GET https://localhost/api/sales?timeFrom=08:00
HTTP 400
[Asserts]
jsonpath "$.error" == "timeFrom and timeTo must be sent together"

# Malformed date.
GET https://localhost/api/sales?from=2026-1-1&to=2026-12-31
HTTP 400
[Asserts]
jsonpath "$.error" == "from must be a date in YYYY-MM-DD format"

# Well-formed date that is not a real calendar date.
GET https://localhost/api/sales?from=2026-13-01&to=2026-12-31
HTTP 400
[Asserts]
jsonpath "$.error" == "from must be a valid calendar date"

# Inverted date range.
GET https://localhost/api/sales?from=2026-02-01&to=2026-01-01
HTTP 400
[Asserts]
jsonpath "$.error" == "from must not be after to"

# Malformed time.
GET https://localhost/api/sales?timeFrom=99:99&timeTo=23:59
HTTP 400
[Asserts]
jsonpath "$.error" == "timeFrom must be a time in HH:MM format"

# Inverted time range.
GET https://localhost/api/sales?timeFrom=10:00&timeTo=09:00
HTTP 400
[Asserts]
jsonpath "$.error" == "timeFrom must not be after timeTo"

# Wide date range: everything is included.
GET https://localhost/api/sales?from=2000-01-01&to=2099-12-31
HTTP 200
[Asserts]
jsonpath "$.items[0].id" == {{sale_id}}

# Date range plus time-of-day range.
GET https://localhost/api/sales?from=2000-01-01&to=2099-12-31&timeFrom=00:00&timeTo=23:59
HTTP 200
[Asserts]
jsonpath "$.items" isCollection

# ------------------------------------------------------------------------------
# 11. Sale items
# ------------------------------------------------------------------------------

# Items joined with products: name and code come from the JOIN.
GET https://localhost/api/sales/{{sale_id}}/items
HTTP 200
[Asserts]
jsonpath "$[0].product_id" == {{product_a_id}}
jsonpath "$[0].quantity" == 2
jsonpath "$[0].price_at_sale" == 1.5
jsonpath "$[0].name" == "HURL Test Cola"
jsonpath "$[0].code" == "{{product_a_code}}"
jsonpath "$[1].name" == "HURL Test Inca"

# Items of a sale that does not exist.
GET https://localhost/api/sales/999999999/items
HTTP 404
[Asserts]
jsonpath "$.error" == "sale not found"

# Invalid sale id.
GET https://localhost/api/sales/abc/items
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

# ------------------------------------------------------------------------------
# 12. Sales export
# ------------------------------------------------------------------------------

# One request with every sale and every item matching the filter.
GET https://localhost/api/sales/export
HTTP 200
[Asserts]
jsonpath "$.sales" isCollection
jsonpath "$.items" isCollection
jsonpath "$.sales[0].id" == {{sale_id}}
jsonpath "$.sales[0].total" == 3.3
jsonpath "$.items[*].sale_id" contains {{sale_id}}

# Export honors the date filter too.
GET https://localhost/api/sales/export?from=2000-01-01&to=2099-12-31
HTTP 200
[Asserts]
jsonpath "$.sales[0].id" == {{sale_id}}

# ...and validates it the same way.
GET https://localhost/api/sales/export?from=2026-02-01&to=2026-01-01
HTTP 400
[Asserts]
jsonpath "$.error" == "from must not be after to"

# ------------------------------------------------------------------------------
# 13. Sale reports
# ------------------------------------------------------------------------------

# The sale has no report yet.
GET https://localhost/api/sales/{{sale_id}}/report
HTTP 404
[Asserts]
jsonpath "$.error" == "report not found"

# Empty reason.
POST https://localhost/api/sales/{{sale_id}}/report
{"reason": ""}
HTTP 400
[Asserts]
jsonpath "$.error" == "reason is required"

# Whitespace-only reason.
POST https://localhost/api/sales/{{sale_id}}/report
{"reason": "   "}
HTTP 400
[Asserts]
jsonpath "$.error" == "reason is required"

# Report created; the reason is stored trimmed.
POST https://localhost/api/sales/{{sale_id}}/report
{"reason": "  damaged box  "}
HTTP 201
[Captures]
report_id: jsonpath "$.id"
[Asserts]
jsonpath "$.sale_id" == {{sale_id}}
jsonpath "$.reason" == "damaged box"
jsonpath "$.reported_at" matches "^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}$"

# A sale can only be reported once.
POST https://localhost/api/sales/{{sale_id}}/report
{"reason": "other reason"}
HTTP 409
[Asserts]
jsonpath "$.error" == "sale already reported"

# Reporting a sale that does not exist.
POST https://localhost/api/sales/999999999/report
{"reason": "why"}
HTTP 404
[Asserts]
jsonpath "$.error" == "sale not found"

# Once reported, the sale id shows up in reportedIds.
GET https://localhost/api/sales
HTTP 200
[Asserts]
jsonpath "$.reportedIds" contains {{sale_id}}

# The stored report can be fetched back.
GET https://localhost/api/sales/{{sale_id}}/report
HTTP 200
[Asserts]
jsonpath "$.id" == {{report_id}}
jsonpath "$.sale_id" == {{sale_id}}
jsonpath "$.reason" == "damaged box"

# Cancel the report.
DELETE https://localhost/api/sales/{{sale_id}}/report
HTTP 204

GET https://localhost/api/sales/{{sale_id}}/report
HTTP 404
[Asserts]
jsonpath "$.error" == "report not found"

# Cancelling twice.
DELETE https://localhost/api/sales/{{sale_id}}/report
HTTP 404
[Asserts]
jsonpath "$.error" == "report not found"

# ------------------------------------------------------------------------------
# 14. Products - delete blocked while referenced by sales
# ------------------------------------------------------------------------------

# The product still has sale items.
DELETE https://localhost/api/products/{{product_a_id}}
HTTP 409
[Asserts]
jsonpath "$.error" == "product has sales and cannot be deleted"

# Deleting a product that does not exist.
DELETE https://localhost/api/products/999999999
HTTP 404
[Asserts]
jsonpath "$.error" == "product not found"

# Invalid product id.
DELETE https://localhost/api/products/abc
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

# A known path with an unregistered method.
PUT https://localhost/api/products
HTTP 405

# ------------------------------------------------------------------------------
# 15. Sales - delete and cleanup
# ------------------------------------------------------------------------------

# Deleting the sale removes its items and report too (cascades).
DELETE https://localhost/api/sales/{{sale_id}}
HTTP 204

GET https://localhost/api/sales/{{sale_id}}/items
HTTP 404
[Asserts]
jsonpath "$.error" == "sale not found"

DELETE https://localhost/api/sales/{{sale_id}}
HTTP 404
[Asserts]
jsonpath "$.error" == "sale not found"

# With the sale gone, the products can be deleted.
DELETE https://localhost/api/products/{{product_a_id}}
HTTP 204

GET https://localhost/api/products/{{product_a_id}}
HTTP 404
[Asserts]
jsonpath "$.error" == "product not found"

DELETE https://localhost/api/products/{{product_b_id}}
HTTP 204

DELETE https://localhost/api/products/{{product_zero_id}}
HTTP 204
