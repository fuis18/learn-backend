# ==============================================================================
# 09-offline-first - API test suite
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
#   email, captures the access JWT returned in the body plus the refresh
#   cookie set by Set-Cookie, then sends `Authorization: Bearer {{auth_token}}`
#   on every protected request. Seeds its own data (one ingredient, two
#   suppliers, three presentations, one stock row, products named "HURL Test
#   ..." that bundle ingredient lines, and one sale) and deletes everything it
#   created at the end, so it can be run again. A fresh database is
#   recommended (test accounts accumulate otherwise).
# - Products are bundles in this stage: they have no price of their own. The
#   price is derived server-side from the items (recipes or ingredients
#   costed through the presentations), so the suite builds the
#   ingredient -> supplier -> presentations -> stock -> product chain first.
#   The units it needs are the ones migration 003 seeds (Gram, Kilogram,
#   Milliliter): it captures them by position from GET /api/units (the list
#   is ordered by id) and asserts what it captured, so a drifted seed fails
#   loudly instead of producing confusing downstream errors.
# - If a run is interrupted halfway, delete the leftover "HURL Test ..." rows
#   before running again (seeding would get a 409).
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
# 2. Authentication - JWT + rotating refresh token
# ------------------------------------------------------------------------------

# Protected endpoints reject requests that carry no access token.
GET https://localhost/api/products
HTTP 401
[Asserts]
jsonpath "$.error" == "authentication required"

# /api/auth/me without an access token is 401 as well.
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

# Registration creates the account and issues an access JWT (in the body)
# plus a rotating refresh token in an HttpOnly cookie. The response carries
# the public user (never a hash).
POST https://localhost/api/auth/register
{
  "username": "HURL Test User",
  "email": "hurl-{{newUuid}}@example.com",
  "password": "hurl-password-123"
}
HTTP 201
[Captures]
auth_email: jsonpath "$.user.email"
auth_user_id: jsonpath "$.user.id"
auth_token: jsonpath "$.access_token"
[Asserts]
jsonpath "$.user.username" == "HURL Test User"
jsonpath "$.user.email" matches "^hurl-[0-9a-f-]{36}@example\\.com$"
jsonpath "$.user.created_at" matches "^[0-9]{4}-[0-9]{2}-[0-9]{2}T"
jsonpath "$.user.password" not exists
jsonpath "$.user.password_hash" not exists
cookie "refresh_token" exists
cookie "refresh_token[HttpOnly]" exists
cookie "refresh_token[SameSite]" == "Lax"
cookie "refresh_token[Path]" == "/api/auth"
# Phase B: the JS-readable companion cookie, so a logged-out page load
# can skip the bootstrap entirely (no refresh 401, no /auth/me 401).
cookie "session_hint" exists
cookie "session_hint[HttpOnly]" not exists
cookie "session_hint[Path]" == "/"

# The access token in the body authenticates /api/auth/me: RequireAuth
# only accepts the Authorization header (the cookie is for /auth/refresh).
GET https://localhost/api/auth/me
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{auth_user_id}}
jsonpath "$.email" == "{{auth_email}}"

# The session also unlocks the protected products API.
GET https://localhost/api/products
Authorization: Bearer {{auth_token}}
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

# Logout deletes the server-side refresh token and clears the cookie. The
# access JWT is stateless and remains valid until it expires, but the
# client drops it from memory and the next protected call returns 401.
POST https://localhost/api/auth/logout
HTTP 204
[Asserts]
# Both cookies are deleted: refresh token and the JS-readable hint.
cookie "refresh_token[Max-Age]" == 0
cookie "session_hint[Max-Age]" == 0

# Both endpoints are locked again once the access token is dropped.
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
jsonpath "$.user.id" == {{auth_user_id}}
jsonpath "$.user.email" == "{{auth_email}}"
cookie "refresh_token" exists
cookie "session_hint" exists

GET https://localhost/api/auth/me
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{auth_user_id}}

# ------------------------------------------------------------------------------
# 3. Units - the catalog seeded by the migrations
# ------------------------------------------------------------------------------

# The catalog is ordered by id; the seed of migration 003 puts Milligram at 1,
# Gram at 2 (the primary MASS unit), Kilogram at 3 and Milliliter at 6. The
# suite needs Gram (the flour's unit), Kilogram (a non-primary MASS unit) and
# Milliliter (a VOLUME primary, for the incompatibility check).
GET https://localhost/api/units
Authorization: Bearer {{auth_token}}
HTTP 200
[Captures]
gram_id: jsonpath "$[1].id"
kilogram_id: jsonpath "$[2].id"
milliliter_id: jsonpath "$[5].id"
[Asserts]
jsonpath "$" isCollection
jsonpath "$[1].name" == "Gram"
jsonpath "$[1].abbreviation" == "g"
jsonpath "$[1].baseMultiplier" == 1
jsonpath "$[1].unitType" == "MASS"
jsonpath "$[1].isPrimary" == true
jsonpath "$[2].name" == "Kilogram"
jsonpath "$[2].abbreviation" == "kg"
jsonpath "$[2].isPrimary" == false
jsonpath "$[5].name" == "Milliliter"
jsonpath "$[5].abbreviation" == "ml"
jsonpath "$[5].unitType" == "VOLUME"
jsonpath "$[5].isPrimary" == true

# POST creates a unit; the response echoes the stored row.
POST https://localhost/api/units
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Barrel",
  "abbreviation": "hurl-bbl",
  "baseMultiplier": 119.24,
  "unitType": "VOLUME",
  "isPrimary": false
}
HTTP 201
[Captures]
unit_barrel_id: jsonpath "$.id"
[Asserts]
jsonpath "$.name" == "HURL Test Barrel"
jsonpath "$.abbreviation" == "hurl-bbl"
jsonpath "$.baseMultiplier" == 119.24
jsonpath "$.unitType" == "VOLUME"
jsonpath "$.isPrimary" == false
header "Location" matches "^/api/units/[0-9]+$"

# The abbreviation is the key of the catalog: a duplicate is a 409.
POST https://localhost/api/units
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Barrel 2",
  "abbreviation": "kg",
  "baseMultiplier": 1,
  "unitType": "MASS",
  "isPrimary": false
}
HTTP 409
[Asserts]
jsonpath "$.error" == "abbreviation already exists"

# Each type already has a primary unit (Gram for MASS); another primary of
# the same type would break conversions.
POST https://localhost/api/units
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Gram Clone",
  "abbreviation": "hurl-g",
  "baseMultiplier": 1,
  "unitType": "MASS",
  "isPrimary": true
}
HTTP 409
[Asserts]
jsonpath "$.error" == "a primary unit already exists for this type"

# Validation, in this order: name, abbreviation, baseMultiplier, unitType.
POST https://localhost/api/units
Authorization: Bearer {{auth_token}}
{"abbreviation": "hurl-x", "baseMultiplier": 1, "unitType": "OTHER"}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

POST https://localhost/api/units
Authorization: Bearer {{auth_token}}
{"name": "HURL Test No Abbr", "baseMultiplier": 1, "unitType": "OTHER"}
HTTP 400
[Asserts]
jsonpath "$.error" == "abbreviation is required"

POST https://localhost/api/units
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Bad Mult", "abbreviation": "hurl-bm", "baseMultiplier": 0, "unitType": "OTHER"}
HTTP 400
[Asserts]
jsonpath "$.error" == "baseMultiplier must be > 0"

POST https://localhost/api/units
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Bad Type", "abbreviation": "hurl-bt", "baseMultiplier": 1, "unitType": "WEIGHT"}
HTTP 400
[Asserts]
jsonpath "$.error" == "unitType must be MASS, VOLUME, UNITS or OTHER"

# unitType is normalized (trimmed + uppercased) before it is validated, so
# " mass " is accepted as MASS.
POST https://localhost/api/units
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Lowercase", "abbreviation": "hurl-lc", "baseMultiplier": 1, "unitType": " mass "}
HTTP 201
[Captures]
unit_lowercase_id: jsonpath "$.id"
[Asserts]
jsonpath "$.unitType" == "MASS"

# GET returns one unit by id.
GET https://localhost/api/units/{{unit_barrel_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{unit_barrel_id}}
jsonpath "$.name" == "HURL Test Barrel"
jsonpath "$.baseMultiplier" == 119.24

# id that does not exist.
GET https://localhost/api/units/999999999
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "unit not found"

# id that is not a positive integer.
GET https://localhost/api/units/abc
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

GET https://localhost/api/units/0
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

# PATCH updates only the fields that are sent.
PATCH https://localhost/api/units/{{unit_barrel_id}}
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Drum",
  "baseMultiplier": 158.98
}
HTTP 200
[Asserts]
jsonpath "$.id" == {{unit_barrel_id}}
jsonpath "$.name" == "HURL Test Drum"
jsonpath "$.abbreviation" == "hurl-bbl"
jsonpath "$.baseMultiplier" == 158.98
jsonpath "$.unitType" == "VOLUME"

# Empty patch.
PATCH https://localhost/api/units/{{unit_barrel_id}}
Authorization: Bearer {{auth_token}}
{}
HTTP 400
[Asserts]
jsonpath "$.error" == "no fields to update"

# Whitespace-only name.
PATCH https://localhost/api/units/{{unit_barrel_id}}
Authorization: Bearer {{auth_token}}
{"name": "   "}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

# Whitespace-only abbreviation.
PATCH https://localhost/api/units/{{unit_barrel_id}}
Authorization: Bearer {{auth_token}}
{"abbreviation": "   "}
HTTP 400
[Asserts]
jsonpath "$.error" == "abbreviation is required"

# Bad multiplier.
PATCH https://localhost/api/units/{{unit_barrel_id}}
Authorization: Bearer {{auth_token}}
{"baseMultiplier": -1}
HTTP 400
[Asserts]
jsonpath "$.error" == "baseMultiplier must be > 0"

# Bad type.
PATCH https://localhost/api/units/{{unit_barrel_id}}
Authorization: Bearer {{auth_token}}
{"unitType": "WEIGHT"}
HTTP 400
[Asserts]
jsonpath "$.error" == "unitType must be MASS, VOLUME, UNITS or OTHER"

# An abbreviation another unit already uses.
PATCH https://localhost/api/units/{{unit_barrel_id}}
Authorization: Bearer {{auth_token}}
{"abbreviation": "kg"}
HTTP 409
[Asserts]
jsonpath "$.error" == "abbreviation already exists"

# Patching a unit that does not exist.
PATCH https://localhost/api/units/999999999
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Ghost"}
HTTP 404
[Asserts]
jsonpath "$.error" == "unit not found"

# Nothing references the lowercase clone, so it can be deleted.
DELETE https://localhost/api/units/{{unit_lowercase_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

# Deleting it twice: the second time there is nothing left.
DELETE https://localhost/api/units/{{unit_lowercase_id}}
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "unit not found"

# ------------------------------------------------------------------------------
# 4. Ingredients and inventory - seed data for the product bundles
# ------------------------------------------------------------------------------

# An ingredient is the canonical item; it lives in the primary unit of its
# type (Gram for MASS).
POST https://localhost/api/ingredients
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Flour",
  "unitId": {{gram_id}}
}
HTTP 201
[Captures]
ingredient_id: jsonpath "$.id"
[Asserts]
jsonpath "$.name" == "HURL Test Flour"
jsonpath "$.unitId" == {{gram_id}}
jsonpath "$.unit.name" == "Gram"
jsonpath "$.unit.isPrimary" == true
jsonpath "$.unitCost" == 0
header "Location" matches "^/api/ingredients/[0-9]+$"

# Ingredients must use a primary unit: presentations and recipe lines convert
# through the base unit, and Kilogram is not the base of MASS.
POST https://localhost/api/ingredients
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Sugar", "unitId": {{kilogram_id}}}
HTTP 400
[Asserts]
jsonpath "$.error" == "unitId must be a primary unit (the base unit of its type)"

# A unit that does not exist.
POST https://localhost/api/ingredients
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Salt", "unitId": 999999}
HTTP 400
[Asserts]
jsonpath "$.error" == "unit not found"

# Blank name (the name is trimmed first).
POST https://localhost/api/ingredients
Authorization: Bearer {{auth_token}}
{"name": "   ", "unitId": {{gram_id}}}
HTTP 400
[Asserts]
jsonpath "$.error" == "name must be between 1 and 80 characters"

# Ingredient names are unique, case-insensitively.
POST https://localhost/api/ingredients
Authorization: Bearer {{auth_token}}
{"name": "hurl test flour", "unitId": {{gram_id}}}
HTTP 409
[Asserts]
jsonpath "$.error" == "name already exists"

# A supplier is seeded first: presentations belong to one.
POST https://localhost/api/admin/suppliers
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Supplier",
  "contact_email": "ventas@hurl-test",
  "phone": "555-0100"
}
HTTP 201
[Captures]
supplier_id: jsonpath "$.id"
[Asserts]
jsonpath "$.name" == "HURL Test Supplier"
jsonpath "$.itemCount" not exists
header "Location" matches "^/api/admin/suppliers/[0-9]+$"

# A second supplier owns the flour sack offer, so the quote can rank two
# different sellers.
POST https://localhost/api/admin/suppliers
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Farm",
  "contact_email": "hola@hurl-test",
  "phone": ""
}
HTTP 201
[Captures]
supplier_b_id: jsonpath "$.id"

# The first presentation: the supplier sells flour in 1000 g packages at
# $2.50 (unitId omitted, so it falls back to the ingredient's own unit,
# Gram).
POST https://localhost/api/admin/presentations
Authorization: Bearer {{auth_token}}
{
  "supplierId": {{supplier_b_id}},
  "ingredientId": {{ingredient_id}},
  "packageQuantity": 1000,
  "price": 2.5
}
HTTP 201
[Captures]
presentation_a_id: jsonpath "$.id"
[Asserts]
jsonpath "$.packageQuantity" == 1000
jsonpath "$.price" == 2.5
jsonpath "$.unitId" == {{gram_id}}
jsonpath "$.unit.name" == "Gram"
jsonpath "$.ingredient.id" == {{ingredient_id}}
jsonpath "$.ingredient.name" == "HURL Test Flour"
jsonpath "$.supplier.id" == {{supplier_b_id}}
jsonpath "$.pricePerBaseUnit" == 0.0025
header "Location" matches "^/api/admin/presentations/[0-9]+$"

# A second presentation: an explicit compatible unit (Kilogram is MASS like
# Gram) — 500 kg of flour at $2.00, a silly-but-valid offer for the rule.
POST https://localhost/api/admin/presentations
Authorization: Bearer {{auth_token}}
{
  "supplierId": {{supplier_id}},
  "ingredientId": {{ingredient_id}},
  "packageQuantity": 500,
  "unitId": {{kilogram_id}},
  "price": 2.0
}
HTTP 201
[Captures]
presentation_b_id: jsonpath "$.id"
[Asserts]
jsonpath "$.unitId" == {{kilogram_id}}
jsonpath "$.unit.name" == "Kilogram"

# A third presentation with price 0 (the rule is price >= 0): a bundle line
# that needs what it contains costs 0.
POST https://localhost/api/admin/presentations
Authorization: Bearer {{auth_token}}
{
  "supplierId": {{supplier_id}},
  "ingredientId": {{ingredient_id}},
  "packageQuantity": 100,
  "price": 0
}
HTTP 201
[Captures]
presentation_zero_id: jsonpath "$.id"
[Asserts]
jsonpath "$.price" == 0

# The package unit must be compatible with the ingredient's unit (Milliliter
# is VOLUME, the flour is MASS).
POST https://localhost/api/admin/presentations
Authorization: Bearer {{auth_token}}
{
  "supplierId": {{supplier_id}},
  "ingredientId": {{ingredient_id}},
  "packageQuantity": 500,
  "unitId": {{milliliter_id}},
  "price": 1
}
HTTP 400
[Asserts]
jsonpath "$.error" == "unit type is not compatible with the ingredient unit"

# An ingredient that does not exist.
POST https://localhost/api/admin/presentations
Authorization: Bearer {{auth_token}}
{"supplierId": {{supplier_id}}, "ingredientId": 999999, "packageQuantity": 100, "price": 1}
HTTP 400
[Asserts]
jsonpath "$.error" == "ingredient not found"

# A supplier that does not exist.
POST https://localhost/api/admin/presentations
Authorization: Bearer {{auth_token}}
{"supplierId": 999999, "ingredientId": {{ingredient_id}}, "packageQuantity": 100, "price": 1}
HTTP 400
[Asserts]
jsonpath "$.error" == "supplier not found"

# Validation: supplierId, ingredientId, packageQuantity, price.
POST https://localhost/api/admin/presentations
Authorization: Bearer {{auth_token}}
{"ingredientId": {{ingredient_id}}, "packageQuantity": 100, "price": 1}
HTTP 400
[Asserts]
jsonpath "$.error" == "supplierId must be a positive integer"

POST https://localhost/api/admin/presentations
Authorization: Bearer {{auth_token}}
{"supplierId": {{supplier_id}}, "ingredientId": {{ingredient_id}}, "packageQuantity": 0, "price": 1}
HTTP 400
[Asserts]
jsonpath "$.error" == "packageQuantity must be > 0"

# Now the pantry: a stock row of the flour with an opening quantity of
# 100 g.
POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Flour Bin",
  "ingredientId": {{ingredient_id}},
  "quantity": 100
}
HTTP 201
[Captures]
inventory_id: jsonpath "$.id"
[Asserts]
jsonpath "$.name" == "HURL Test Flour Bin"
jsonpath "$.quantity" == 100
jsonpath "$.ingredient.id" == {{ingredient_id}}
jsonpath "$.ingredient.name" == "HURL Test Flour"
jsonpath "$.unitId" == {{gram_id}}
jsonpath "$.unit.abbreviation" == "g"
header "Location" matches "^/api/inventory/[0-9]+$"

# Adding stock measured in another compatible unit: +2 kg becomes +2000 g,
# so the accumulated quantity reads 2100 (the "Quantity / unit" column).
POST https://localhost/api/inventory/{{inventory_id}}/stock
Authorization: Bearer {{auth_token}}
{"quantity": 2, "unitId": {{kilogram_id}}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{inventory_id}}
jsonpath "$.quantity" == 2100

# Stock additions must be positive and measured in a compatible unit.
POST https://localhost/api/inventory/{{inventory_id}}/stock
Authorization: Bearer {{auth_token}}
{"quantity": 0}
HTTP 400
[Asserts]
jsonpath "$.error" == "quantity must be > 0"

POST https://localhost/api/inventory/{{inventory_id}}/stock
Authorization: Bearer {{auth_token}}
{"quantity": 1, "unitId": {{milliliter_id}}}
HTTP 400
[Asserts]
jsonpath "$.error" == "unit type is not compatible with the ingredient unit"

# Inventory validation: name and quantity.
POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{"ingredientId": {{ingredient_id}}, "quantity": 1}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Bad Quantity", "ingredientId": {{ingredient_id}}, "quantity": -1}
HTTP 400
[Asserts]
jsonpath "$.error" == "quantity must be >= 0"

# Inventory names are unique too (case-insensitively).
POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{"name": "HURL TEST FLOUR BIN", "ingredientId": {{ingredient_id}}, "quantity": 1}
HTTP 409
[Asserts]
jsonpath "$.error" == "name already exists"

# The quote answers "who sells me 1000 g of this flour, and for how much":
# the free 100 g presentation wins (10 packages, $0.00 total), the 1000 g
# sack is exact at $2.50, and the 500 kg offer pays $2.00 plus almost $2.00
# of leftover value (score 3.996).
GET https://localhost/api/inventory/quote?ingredientId={{ingredient_id}}&quantity=1000
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.ingredientId" == {{ingredient_id}}
jsonpath "$.ingredientName" == "HURL Test Flour"
jsonpath "$.needed" == 1000
jsonpath "$.unit" == "g"
jsonpath "$.candidates[0].best" == true
jsonpath "$.candidates[0].id" == {{presentation_zero_id}}
jsonpath "$.candidates[0].packages" == 10
jsonpath "$.candidates[0].amount" == 1000
jsonpath "$.candidates[0].total" == 0
jsonpath "$.candidates[0].leftover" == 0
jsonpath "$.candidates[0].supplier.name" == "HURL Test Supplier"
jsonpath "$.candidates[1].id" == {{presentation_a_id}}
jsonpath "$.candidates[1].packages" == 1
jsonpath "$.candidates[1].total" == 2.5
jsonpath "$.candidates[1].score" == 2.5
jsonpath "$.candidates[2].id" == {{presentation_b_id}}
jsonpath "$.candidates[2].total" == 2.0
jsonpath "$.candidates[2].leftover" == 499000

# The quantity can arrive in any compatible unit: 2 kg is read as 2000 g.
GET https://localhost/api/inventory/quote?ingredientId={{ingredient_id}}&quantity=2&unitId={{kilogram_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.needed" == 2000

# Quote validation: quantity and ingredient.
GET https://localhost/api/inventory/quote?ingredientId={{ingredient_id}}&quantity=0
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "quantity must be > 0"

GET https://localhost/api/inventory/quote?ingredientId=999999&quantity=1
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "ingredient not found"

# ?like= looks up stock rows by name (the inventory page search uses it).
GET https://localhost/api/inventory?like=hurl
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$" isCollection
jsonpath "$[*].name" contains "HURL Test Flour Bin"


# ------------------------------------------------------------------------------
# POST without code: the backend generates it from its own sequence. The
# price is derived from the items: the 1000 g line costs $2.50 exactly (the
# 1000 g presentation covers it) and the 300 g line costs 2.50 * 300/1000 =
# $0.75 — the closest presentation that covers, paid proportionally.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Cola",
  "items": [
    {"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1000},
    {"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 300}
  ]
}
HTTP 201
[Captures]
product_a_id: jsonpath "$.id"
product_a_code: jsonpath "$.code"
[Asserts]
jsonpath "$.name" == "HURL Test Cola"
jsonpath "$.code" matches "^[0-9]+$"
jsonpath "$.price" == 3.25
jsonpath "$.items[0].lineType" == "ingredient"
jsonpath "$.items[0].ingredientId" == {{ingredient_id}}
jsonpath "$.items[0].ingredientName" == "HURL Test Flour"
jsonpath "$.items[0].quantity" == 1000
jsonpath "$.items[0].unitPrice" == 0.0025
jsonpath "$.items[0].lineTotal" == 2.5
jsonpath "$.items[1].quantity" == 300
jsonpath "$.items[1].unitPrice" == 0.0025
jsonpath "$.items[1].lineTotal" == 0.75
header "Location" matches "^/api/products/[0-9]+$"

# POST with an explicit code: kept as sent (the sequence moves past it).
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{
  "code": "7777",
  "name": "HURL Test Inca",
  "items": [
    {"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1000}
  ]
}
HTTP 201
[Captures]
product_b_id: jsonpath "$.id"
product_b_code: jsonpath "$.code"
[Asserts]
jsonpath "$.code" == "7777"
jsonpath "$.name" == "HURL Test Inca"
jsonpath "$.price" == 2.5
header "Location" matches "^/api/products/[0-9]+$"

# A bundle of the free presentation: the 100 g line costs 0 (price >= 0 is
# the rule on the presentation side).
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Zero",
  "items": [
    {"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 100}
  ]
}
HTTP 201
[Captures]
product_zero_id: jsonpath "$.id"
[Asserts]
jsonpath "$.price" == 0


# ------------------------------------------------------------------------------
# code with non-digits.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"code": "12a", "name": "HURL Test Bad Code", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "code must contain only digits"

# missing name.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"code": "123", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

# whitespace-only name.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "   ", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

# An empty bundle has no price and no meaning: at least one line is required.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test No Items"}
HTTP 400
[Asserts]
jsonpath "$.error" == "a product must contain at least one item"

# Unknown line type.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Bad Type", "items": [{"lineType": "bundle", "ingredientId": {{ingredient_id}}, "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "item lineType must be recipe or ingredient"

# Recipe line without its id.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test No Recipe", "items": [{"lineType": "recipe", "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "recipe item requires a recipeId"

# Recipe line that also sets an ingredient id.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Mixed Refs", "items": [{"lineType": "recipe", "recipeId": 1, "ingredientId": {{ingredient_id}}, "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "recipe item must not set ingredientId"

# Ingredient line without its id.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test No Ingredient", "items": [{"lineType": "ingredient", "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "ingredient item requires an ingredientId"

# Ingredient line that also sets a recipe id.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Mixed Refs 2", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "recipeId": 1, "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "ingredient item must not set recipeId"

# Quantity must be positive.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Bad Quantity", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 0}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "item quantity must be > 0"

# A recipe that does not exist.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Missing Recipe", "items": [{"lineType": "recipe", "recipeId": 999999, "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "recipe not found"

# An ingredient that does not exist.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Missing Ingredient", "items": [{"lineType": "ingredient", "ingredientId": 999999, "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "ingredient not found"

# duplicate name (the check is case-insensitive).
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "hurl test cola", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]}
HTTP 409
[Asserts]
jsonpath "$.error" == "name already exists"

# duplicate code.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"code": "7777", "name": "HURL Test Dup Code", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]}
HTTP 409
[Asserts]
jsonpath "$.error" == "code already exists"

# body that is not JSON at all.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
```
this is not json
```
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# The price is derived now: it is not part of the model anymore, and the
# decoder rejects fields that are not in it.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test With Price", "price": 3.5, "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"


# ------------------------------------------------------------------------------
# Plain list: every product, ordered by id, each with its items and its
# derived price.
GET https://localhost/api/products
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$" isCollection
jsonpath "$[*].id" contains {{product_a_id}}
jsonpath "$[*].name" contains "HURL Test Inca"

# ?code=: exact match on a numeric code, bundle included.
GET https://localhost/api/products?code={{product_b_code}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$[0].name" == "HURL Test Inca"
jsonpath "$[0].code" == "{{product_b_code}}"
jsonpath "$[0].price" == 2.5
jsonpath "$[0].items[0].ingredientId" == {{ingredient_id}}
jsonpath "$[0].items[0].lineTotal" == 2.5

# ?code= rejects non-digits.
GET https://localhost/api/products?code=12a
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "code must contain only digits"

# ?name=: exact match, case-insensitive.
GET https://localhost/api/products?name=hurl%20test%20cola
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$[0].id" == {{product_a_id}}
jsonpath "$[0].name" == "HURL Test Cola"

# ?like=: case-insensitive partial match, capped at 20 rows.
GET https://localhost/api/products?like=hurl
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$" isCollection
jsonpath "$[*].name" contains "HURL Test Cola"
jsonpath "$[*].name" contains "HURL Test Zero"


# ------------------------------------------------------------------------------
GET https://localhost/api/products/{{product_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{product_a_id}}
jsonpath "$.code" == "{{product_a_code}}"
jsonpath "$.name" == "HURL Test Cola"
jsonpath "$.price" == 3.25
jsonpath "$.items[0].ingredientId" == {{ingredient_id}}
jsonpath "$.items[0].quantity" == 1000
jsonpath "$.items[0].unitPrice" == 0.0025
jsonpath "$.items[1].ingredientId" == {{ingredient_id}}
jsonpath "$.items[1].quantity" == 300
# A line only serializes the name of the side it points to.
jsonpath "$.items[0].recipeName" not exists
jsonpath "$.items[0].recipeId" == 0

# id that does not exist.
GET https://localhost/api/products/999999999
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "product not found"

# id that is not a positive integer.
GET https://localhost/api/products/abc
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

GET https://localhost/api/products/0
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"


# ------------------------------------------------------------------------------
# PATCH replaces the name AND the items wholesale: the code stays as it was
# generated. Four exact 1000 g lines reprice the bundle to 4 x 2.5 = 10.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Inca",
  "items": [
    {"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1000},
    {"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1000},
    {"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1000},
    {"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1000}
  ]
}
HTTP 200
[Asserts]
jsonpath "$.code" == "7777"
jsonpath "$.name" == "HURL Test Inca"
jsonpath "$.price" == 10.0
jsonpath "$.items[0].ingredientId" == {{ingredient_id}}
jsonpath "$.items[0].quantity" == 1000
jsonpath "$.items[0].unitPrice" == 0.0025
jsonpath "$.items[0].lineTotal" == 2.5
jsonpath "$.items[3].lineTotal" == 2.5

# "price" was a field of the model in the previous stage: now that the price
# is derived, the decoder rejects the field outright.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{"price": 4.25}
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# A body with only a name has no lines to price: both name and items are
# required.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Inca"}
HTTP 400
[Asserts]
jsonpath "$.error" == "a product must contain at least one item"

# Empty patch: nothing to update.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

# Another product already uses that name.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Cola",
  "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]
}
HTTP 409
[Asserts]
jsonpath "$.error" == "name already exists"

# Whitespace-only name.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{
  "name": "   ",
  "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]
}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

# A bad line inside the replacement.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Inca",
  "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": -1}]
}
HTTP 400
[Asserts]
jsonpath "$.error" == "item quantity must be > 0"

# An ingredient that does not exist, inside the replacement.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Inca",
  "items": [{"lineType": "ingredient", "ingredientId": 999999, "quantity": 1}]
}
HTTP 400
[Asserts]
jsonpath "$.error" == "ingredient not found"

# Patching a product that does not exist.
PATCH https://localhost/api/products/999999999
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Ghost",
  "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]
}
HTTP 404
[Asserts]
jsonpath "$.error" == "product not found"


# ------------------------------------------------------------------------------
# 10. Sales - create
# ------------------------------------------------------------------------------

# The body total (999) is advisory only: the server recomputes it from the
# items, 2 x 1.5 + 3 x 0.1 = 3.3, rounded to two decimals. The price at
# sale is what the cashier charges, independent of the derived product price.
POST https://localhost/api/sales
Authorization: Bearer {{auth_token}}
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

# ------------------------------------------------------------------------------
# 11. Sales - create validation errors
# ------------------------------------------------------------------------------

# No items at all.
POST https://localhost/api/sales
Authorization: Bearer {{auth_token}}
{"total": 5}
HTTP 400
[Asserts]
jsonpath "$.error" == "items must not be empty"

# product_id must be positive.
POST https://localhost/api/sales
Authorization: Bearer {{auth_token}}
{"items": [{"product_id": 0, "quantity": 1, "price": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "items[0].product_id must be a positive integer"

# quantity must be >= 0.
POST https://localhost/api/sales
Authorization: Bearer {{auth_token}}
{"items": [{"product_id": {{product_a_id}}, "quantity": -1, "price": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "items[0].quantity must be >= 0"

# price must be >= 0.
POST https://localhost/api/sales
Authorization: Bearer {{auth_token}}
{"items": [{"product_id": {{product_a_id}}, "quantity": 1, "price": -1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "items[0].price must be >= 0"

# The same product twice in one sale.
POST https://localhost/api/sales
Authorization: Bearer {{auth_token}}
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
Authorization: Bearer {{auth_token}}
{"items": [{"product_id": 99999999, "quantity": 1, "price": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "product 99999999 does not exist"

# Body that is not JSON at all.
POST https://localhost/api/sales
Authorization: Bearer {{auth_token}}
```
not json
```
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# Unknown field.
POST https://localhost/api/sales
Authorization: Bearer {{auth_token}}
{"total": 1, "items": [], "extra": true}
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# ------------------------------------------------------------------------------
# 12. Sales - list, pagination and date/time filters
# ------------------------------------------------------------------------------

# The response carries the page plus the aggregates of the whole filtered set:
# count, total (reported sales excluded) and reportedIds.
GET https://localhost/api/sales
Authorization: Bearer {{auth_token}}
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
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.items[0].id" == {{sale_id}}
jsonpath "$.count" >= 1

# Second page (may be empty, but must be a valid page).
GET https://localhost/api/sales?limit=1&offset=1
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.items" isCollection

# limit out of range or not a number.
GET https://localhost/api/sales?limit=0
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "limit must be an integer between 1 and 100"

GET https://localhost/api/sales?limit=101
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "limit must be an integer between 1 and 100"

GET https://localhost/api/sales?limit=abc
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "limit must be an integer between 1 and 100"

# Negative offset.
GET https://localhost/api/sales?offset=-1
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "offset must be a non-negative integer"

# from and to must be sent together.
GET https://localhost/api/sales?from=2000-01-01
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "from and to must be sent together"

# timeFrom and timeTo must be sent together.
GET https://localhost/api/sales?timeFrom=08:00
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "timeFrom and timeTo must be sent together"

# Malformed date.
GET https://localhost/api/sales?from=2026-1-1&to=2026-12-31
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "from must be a date in YYYY-MM-DD format"

# Well-formed date that is not a real calendar date.
GET https://localhost/api/sales?from=2026-13-01&to=2026-12-31
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "from must be a valid calendar date"

# Inverted date range.
GET https://localhost/api/sales?from=2026-02-01&to=2026-01-01
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "from must not be after to"

# Malformed time.
GET https://localhost/api/sales?timeFrom=99:99&timeTo=23:59
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "timeFrom must be a time in HH:MM format"

# Inverted time range.
GET https://localhost/api/sales?timeFrom=10:00&timeTo=09:00
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "timeFrom must not be after timeTo"

# Wide date range: everything is included.
GET https://localhost/api/sales?from=2000-01-01&to=2099-12-31
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.items[0].id" == {{sale_id}}

# Date range plus time-of-day range.
GET https://localhost/api/sales?from=2000-01-01&to=2099-12-31&timeFrom=00:00&timeTo=23:59
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.items" isCollection

# ------------------------------------------------------------------------------
# 13. Sale items
# ------------------------------------------------------------------------------

# Items joined with products: name and code come from the JOIN.
GET https://localhost/api/sales/{{sale_id}}/items
Authorization: Bearer {{auth_token}}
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
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "sale not found"

# Invalid sale id.
GET https://localhost/api/sales/abc/items
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

# ------------------------------------------------------------------------------
# 14. Sales export
# ------------------------------------------------------------------------------

# One request with every sale and every item matching the filter.
GET https://localhost/api/sales/export
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.sales" isCollection
jsonpath "$.items" isCollection
jsonpath "$.sales[0].id" == {{sale_id}}
jsonpath "$.sales[0].total" == 3.3
jsonpath "$.items[*].sale_id" contains {{sale_id}}

# Export honors the date filter too.
GET https://localhost/api/sales/export?from=2000-01-01&to=2099-12-31
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.sales[0].id" == {{sale_id}}

# ...and validates it the same way.
GET https://localhost/api/sales/export?from=2026-02-01&to=2026-01-01
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "from must not be after to"

# ------------------------------------------------------------------------------
# 15. Sale reports
# ------------------------------------------------------------------------------

# The sale has no report yet.
GET https://localhost/api/sales/{{sale_id}}/report
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "report not found"

# Empty reason.
POST https://localhost/api/sales/{{sale_id}}/report
Authorization: Bearer {{auth_token}}
{"reason": ""}
HTTP 400
[Asserts]
jsonpath "$.error" == "reason is required"

# Whitespace-only reason.
POST https://localhost/api/sales/{{sale_id}}/report
Authorization: Bearer {{auth_token}}
{"reason": "   "}
HTTP 400
[Asserts]
jsonpath "$.error" == "reason is required"

# Report created; the reason is stored trimmed.
POST https://localhost/api/sales/{{sale_id}}/report
Authorization: Bearer {{auth_token}}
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
Authorization: Bearer {{auth_token}}
{"reason": "other reason"}
HTTP 409
[Asserts]
jsonpath "$.error" == "sale already reported"

# Reporting a sale that does not exist.
POST https://localhost/api/sales/999999999/report
Authorization: Bearer {{auth_token}}
{"reason": "why"}
HTTP 404
[Asserts]
jsonpath "$.error" == "sale not found"

# Once reported, the sale id shows up in reportedIds.
GET https://localhost/api/sales
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.reportedIds" contains {{sale_id}}

# The stored report can be fetched back.
GET https://localhost/api/sales/{{sale_id}}/report
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{report_id}}
jsonpath "$.sale_id" == {{sale_id}}
jsonpath "$.reason" == "damaged box"

# Cancel the report.
DELETE https://localhost/api/sales/{{sale_id}}/report
Authorization: Bearer {{auth_token}}
HTTP 204

GET https://localhost/api/sales/{{sale_id}}/report
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "report not found"

# Cancelling twice.
DELETE https://localhost/api/sales/{{sale_id}}/report
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "report not found"

# ------------------------------------------------------------------------------
# 16. Units in use, and products - delete blocked while referenced
# ------------------------------------------------------------------------------

# Gram is in use now (the flour is measured in it): its type cannot change
# because existing conversions would silently become invalid.
PATCH https://localhost/api/units/{{gram_id}}
Authorization: Bearer {{auth_token}}
{"unitType": "VOLUME"}
HTTP 409
[Asserts]
jsonpath "$.error" == "cannot change the type of a unit that is in use"

# ...and it cannot be deleted either.
DELETE https://localhost/api/units/{{gram_id}}
Authorization: Bearer {{auth_token}}
HTTP 409
[Asserts]
jsonpath "$.error" == "unit is in use"

# The product still has sale items.
DELETE https://localhost/api/products/{{product_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 409
[Asserts]
jsonpath "$.error" == "product has sales and cannot be deleted"

# Deleting a product that does not exist.
DELETE https://localhost/api/products/999999999
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "product not found"

# Invalid product id.
DELETE https://localhost/api/products/abc
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

# A known path with an unregistered method.
PUT https://localhost/api/products
Authorization: Bearer {{auth_token}}
HTTP 405

# ------------------------------------------------------------------------------
# 17. Cleanup - delete the seed data
# ------------------------------------------------------------------------------

# Deleting the sale removes its items and report too (cascades).
DELETE https://localhost/api/sales/{{sale_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

GET https://localhost/api/sales/{{sale_id}}/items
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "sale not found"

DELETE https://localhost/api/sales/{{sale_id}}
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "sale not found"

# The ingredient cannot go yet: the presentations, the stock row and the
# products still use it.
DELETE https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
HTTP 409
[Asserts]
jsonpath "$.error" == "ingredient is used by a recipe, a presentation, the inventory or a product"

# With the sale gone, the products can be deleted (their bundle lines go with
# them, cascading).
DELETE https://localhost/api/products/{{product_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

GET https://localhost/api/products/{{product_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "product not found"

DELETE https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

DELETE https://localhost/api/products/{{product_zero_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

# The presentations go next (nothing references them but the ingredient).
DELETE https://localhost/api/admin/presentations/{{presentation_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

DELETE https://localhost/api/admin/presentations/{{presentation_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

DELETE https://localhost/api/admin/presentations/{{presentation_zero_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

# A presentation that is already gone.
DELETE https://localhost/api/admin/presentations/{{presentation_zero_id}}
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "presentation not found"

# Then the suppliers: their presentations are already deleted, so the
# cascade has nothing left to take.
DELETE https://localhost/api/admin/suppliers/{{supplier_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

DELETE https://localhost/api/admin/suppliers/{{supplier_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

# The stock row follows.
DELETE https://localhost/api/inventory/{{inventory_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

# The barrel unit is gone with the rest of the throwaway data.
DELETE https://localhost/api/units/{{unit_barrel_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

# And finally the ingredient itself: the seed data of the suite is gone.
DELETE https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

GET https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "ingredient not found"
