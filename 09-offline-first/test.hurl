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
#   on every protected request. Seeds its own data (two ingredients with
#   stock, two suppliers, three purchase offers, products named "HURL Test
#   ..." that bundle ingredient lines, and one sale) and deletes everything it
#   created at the end, so it can be run again. A fresh database is
#   recommended (test accounts accumulate otherwise).
# - Ingredients are the center of the model: each carries the on-hand stock
#   in its base unit and its price comes from the cheapest purchase offer.
#   Products cache their price (products.price) and derive their stock
#   (products.stock, read-only in the API): a database view computes how
#   many bundles the current ingredient stock allows and triggers refresh
#   the column whenever an ingredient, a recipe or a bundle line changes.
#   Every bundle line names the unit it is measured in (unitId, required).
#   Every sale spends the stock of the ingredients its bundles consume: a
#   sale that cannot be paid for in stock is rejected as a whole (409,
#   nothing registered) and deleting a sale gives the stock back, which
#   also moves the derived product stock. The suite builds the ingredient ->
#   supplier -> inventory -> product -> sale chain in that order. The units it needs
#   are the ones migration 003 seeds (Gram, Kilogram, Milliliter): it
#   captures them by position from GET /api/units (the list is ordered by
#   id) and asserts what it captured, so a drifted seed fails loudly
#   instead of producing confusing downstream errors.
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
# 4. Ingredients, suppliers and inventory - stock and purchase offers
# ------------------------------------------------------------------------------

# An ingredient is the canonical item; it lives in the primary unit of its
# type (Gram for MASS) and carries the on-hand stock in that unit. Its price
# is not stored: it comes from the cheapest offer that contains it.
POST https://localhost/api/ingredients
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Flour",
  "unitId": {{gram_id}},
  "stock": 50000
}
HTTP 201
[Captures]
ingredient_id: jsonpath "$.id"
[Asserts]
jsonpath "$.name" == "HURL Test Flour"
jsonpath "$.stock" == 50000
jsonpath "$.unitId" == {{gram_id}}
jsonpath "$.unit.name" == "Gram"
jsonpath "$.unit.isPrimary" == true
jsonpath "$.unitCost" == 0
header "Location" matches "^/api/ingredients/[0-9]+$"

# A second ingredient: the free line of a bundle. Its only offer costs 0, so
# the products that carry it keep that line at 0.
POST https://localhost/api/ingredients
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Freebie",
  "unitId": {{gram_id}},
  "stock": 1000
}
HTTP 201
[Captures]
freebie_id: jsonpath "$.id"
[Asserts]
jsonpath "$.name" == "HURL Test Freebie"
jsonpath "$.stock" == 1000

# Ingredients must use a primary unit: offers and recipe lines convert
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

# Negative stock is not physical: the API refuses it on the way in.
POST https://localhost/api/ingredients
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Negative", "unitId": {{gram_id}}, "stock": -1}
HTTP 400
[Asserts]
jsonpath "$.error" == "stock must be >= 0"

# Ingredient names are unique, case-insensitively.
POST https://localhost/api/ingredients
Authorization: Bearer {{auth_token}}
{"name": "hurl test flour", "unitId": {{gram_id}}}
HTTP 409
[Asserts]
jsonpath "$.error" == "name already exists"

# PATCH moves the stock (the count when a purchase is registered by hand).
PATCH https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
{"stock": 49000}
HTTP 200
[Asserts]
jsonpath "$.stock" == 49000

PATCH https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
{"stock": -1}
HTTP 400
[Asserts]
jsonpath "$.error" == "stock must be >= 0"

PATCH https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
{}
HTTP 400
[Asserts]
jsonpath "$.error" == "no fields to update (send name, stock and/or unitId)"

# Back to the seed value: the rest of the suite does the stock math with it.
PATCH https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
{"stock": 50000}
HTTP 200
[Asserts]
jsonpath "$.stock" == 50000

# Two suppliers own the offers below, so the quote can rank two different
# sellers of the same flour.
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
[Asserts]
jsonpath "$.name" == "HURL Test Farm"

# Supplier validation: the name and the email are required.
POST https://localhost/api/admin/suppliers
Authorization: Bearer {{auth_token}}
{"name": "   ", "contact_email": "x@hurl-test"}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

POST https://localhost/api/admin/suppliers
Authorization: Bearer {{auth_token}}
{"name": "HURL Test No Email"}
HTTP 400
[Asserts]
jsonpath "$.error" == "contact_email is required"

# The list carries every supplier, ordered by id.
GET https://localhost/api/admin/suppliers
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$" isCollection
jsonpath "$[*].name" contains "HURL Test Supplier"
jsonpath "$[*].name" contains "HURL Test Farm"

GET https://localhost/api/admin/suppliers/999999
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "supplier not found"

GET https://localhost/api/admin/suppliers/abc
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

# A full edit (the form always sends every field); the email is stored
# lowercased.
PATCH https://localhost/api/admin/suppliers/{{supplier_id}}
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Supplier Ltd", "contact_email": "VENTAS@hurl-test", "phone": "555-0199"}
HTTP 200
[Asserts]
jsonpath "$.name" == "HURL Test Supplier Ltd"
jsonpath "$.contact_email" == "ventas@hurl-test"

PATCH https://localhost/api/admin/suppliers/{{supplier_id}}
Authorization: Bearer {{auth_token}}
{"name": "   ", "contact_email": "ventas@hurl-test", "phone": ""}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

PATCH https://localhost/api/admin/suppliers/{{supplier_id}}
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Supplier Ltd"}
HTTP 400
[Asserts]
jsonpath "$.error" == "contact_email is required"

# Back to the seed name: the quote below reads it.
PATCH https://localhost/api/admin/suppliers/{{supplier_id}}
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Supplier", "contact_email": "ventas@hurl-test", "phone": "555-0100"}
HTTP 200
[Asserts]
jsonpath "$.name" == "HURL Test Supplier"

# The first offer: the supplier sells flour in 1000 g packages at $2.00
# (unitId omitted, so it falls back to the ingredient's own unit, Gram). The
# name is not stored: the API derives it from the ingredient and the package.
POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{
  "supplierId": {{supplier_b_id}},
  "ingredientId": {{ingredient_id}},
  "packageQuantity": 1000,
  "price": 2.0
}
HTTP 201
[Captures]
inventory_a_id: jsonpath "$.id"
[Asserts]
jsonpath "$.name" == "HURL Test Flour — 1000 g"
jsonpath "$.price" == 2.0
jsonpath "$.packageQuantity" == 1000
jsonpath "$.unitId" == {{gram_id}}
jsonpath "$.unit.name" == "Gram"
jsonpath "$.ingredient.id" == {{ingredient_id}}
jsonpath "$.ingredient.name" == "HURL Test Flour"
jsonpath "$.supplier.id" == {{supplier_b_id}}
jsonpath "$.supplier.name" == "HURL Test Farm"
jsonpath "$.stock" not exists
header "Location" matches "^/api/inventory/[0-9]+$"

# A second offer: an explicit compatible unit (Kilogram is MASS like Gram)
# at 15.00 for 5 kg = 0.003 per gram: more expensive than the first, so the
# cheapest one still wins.
POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{
  "supplierId": {{supplier_id}},
  "ingredientId": {{ingredient_id}},
  "packageQuantity": 5,
  "unitId": {{kilogram_id}},
  "price": 15.0
}
HTTP 201
[Captures]
inventory_b_id: jsonpath "$.id"
[Asserts]
jsonpath "$.name" == "HURL Test Flour — 5 kg"
jsonpath "$.unitId" == {{kilogram_id}}
jsonpath "$.unit.name" == "Kilogram"
jsonpath "$.supplier.id" == {{supplier_id}}

# A third offer with price 0 (the rule is price >= 0): the free line of a
# bundle has a unit price of 0.
POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{
  "supplierId": {{supplier_id}},
  "ingredientId": {{freebie_id}},
  "packageQuantity": 100,
  "price": 0
}
HTTP 201
[Captures]
inventory_zero_id: jsonpath "$.id"
[Asserts]
jsonpath "$.name" == "HURL Test Freebie — 100 g"
jsonpath "$.price" == 0

# One supplier with the count of packages it sells: two offers for the first
# supplier (the 5 kg sack and the free 100 g), one for the second.
GET https://localhost/api/admin/suppliers/{{supplier_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{supplier_id}}
jsonpath "$.name" == "HURL Test Supplier"
jsonpath "$.contact_email" == "ventas@hurl-test"
jsonpath "$.itemCount" == 2

GET https://localhost/api/admin/suppliers/{{supplier_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.itemCount" == 1

# name and stock are not fields of an offer: the decoder rejects unknown
# fields outright.
POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Flour Sack",
  "supplierId": {{supplier_id}},
  "ingredientId": {{ingredient_id}},
  "packageQuantity": 1000,
  "price": 2.0
}
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{
  "stock": 10,
  "supplierId": {{supplier_id}},
  "ingredientId": {{ingredient_id}},
  "packageQuantity": 1000,
  "price": 2.0
}
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# The package unit must be compatible with the ingredient's unit (Milliliter
# is VOLUME, the flour is MASS).
POST https://localhost/api/inventory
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
POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{"supplierId": {{supplier_id}}, "ingredientId": 999999, "packageQuantity": 100, "price": 1}
HTTP 400
[Asserts]
jsonpath "$.error" == "ingredient not found"

# A supplier that does not exist: the offer would be nobody's.
POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{"supplierId": 999999, "ingredientId": {{ingredient_id}}, "packageQuantity": 100, "price": 1}
HTTP 400
[Asserts]
jsonpath "$.error" == "supplier not found"

# Validation, in this order: price, ingredientId, supplierId, packageQuantity.
POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{"price": -0.01, "supplierId": {{supplier_id}}, "ingredientId": {{ingredient_id}}, "packageQuantity": 100}
HTTP 400
[Asserts]
jsonpath "$.error" == "price must be >= 0"

POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{"price": 1, "supplierId": {{supplier_id}}, "ingredientId": 0, "packageQuantity": 100}
HTTP 400
[Asserts]
jsonpath "$.error" == "ingredientId must be a positive integer"

POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{"price": 1, "ingredientId": {{ingredient_id}}, "packageQuantity": 100}
HTTP 400
[Asserts]
jsonpath "$.error" == "supplierId must be a positive integer"

POST https://localhost/api/inventory
Authorization: Bearer {{auth_token}}
{"price": 1, "supplierId": {{supplier_id}}, "ingredientId": {{ingredient_id}}, "packageQuantity": 0}
HTTP 400
[Asserts]
jsonpath "$.error" == "packageQuantity must be > 0"

# PATCH applies only the fields that are sent and keeps the derived name.
PATCH https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
{"price": 2.5}
HTTP 200
[Asserts]
jsonpath "$.price" == 2.5
jsonpath "$.name" == "HURL Test Flour — 1000 g"

# Back to 2.00: the rest of the suite prices the flour at 0.002 per gram.
PATCH https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
{"price": 2.0}
HTTP 200
[Asserts]
jsonpath "$.price" == 2.0

PATCH https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
{}
HTTP 400
[Asserts]
jsonpath "$.error" == "no fields to update (send price, ingredientId, supplierId, packageQuantity and/or unitId)"

PATCH https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
{"price": -1}
HTTP 400
[Asserts]
jsonpath "$.error" == "price must be >= 0"

PATCH https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
{"packageQuantity": 0}
HTTP 400
[Asserts]
jsonpath "$.error" == "packageQuantity must be > 0"

PATCH https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
{"unitId": 0}
HTTP 400
[Asserts]
jsonpath "$.error" == "unitId must be a positive integer"

PATCH https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
{"supplierId": 999999}
HTTP 400
[Asserts]
jsonpath "$.error" == "supplier not found"

PATCH https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Renamed"}
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# One offer with its ingredient and its supplier next to it.
GET https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{inventory_a_id}}
jsonpath "$.name" == "HURL Test Flour — 1000 g"
jsonpath "$.ingredient.name" == "HURL Test Flour"
jsonpath "$.supplier.name" == "HURL Test Farm"

GET https://localhost/api/inventory/999999
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "inventory item not found"

GET https://localhost/api/inventory/abc
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

# ?like= looks up offers by the name of their ingredient (the accordion of
# the ingredients page uses it).
GET https://localhost/api/inventory?like=hurl
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$" isCollection
jsonpath "$[*].name" contains "HURL Test Flour — 1000 g"
jsonpath "$[*].name" contains "HURL Test Freebie — 100 g"

# ?supplierId= narrows the list to one supplier's offers (the accordion of
# the suppliers page uses it).
GET https://localhost/api/inventory?supplierId={{supplier_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$[*].id" contains {{inventory_b_id}}
jsonpath "$[*].id" contains {{inventory_zero_id}}
jsonpath "$[*].id" not contains {{inventory_a_id}}
jsonpath "$[*].supplier.id" contains {{supplier_id}}

# The ingredient search of the product form, with the stock attached.
GET https://localhost/api/ingredients?like=hurl
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$" isCollection
jsonpath "$[*].name" contains "HURL Test Flour"
jsonpath "$[*].name" contains "HURL Test Freebie"
jsonpath "$[0].stock" == 50000

# One ingredient with its derived price: the cheapest offer converted to the
# base unit (2.00 for 1000 g beats 15.00 for 5000 g -> 0.002/g).
GET https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{ingredient_id}}
jsonpath "$.stock" == 50000
jsonpath "$.unitCost" == 0.002

# The freebie is priced at 0: its only offer costs nothing.
GET https://localhost/api/ingredients/{{freebie_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 1000
jsonpath "$.unitCost" == 0

# Adding stock measured in another compatible unit: +2 kg becomes +2000 g,
# so the accumulated stock reads 52000.
POST https://localhost/api/ingredients/{{ingredient_id}}/stock
Authorization: Bearer {{auth_token}}
{"quantity": 2, "unitId": {{kilogram_id}}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{ingredient_id}}
jsonpath "$.stock" == 52000

# Stock additions must be positive and measured in a compatible unit.
POST https://localhost/api/ingredients/{{ingredient_id}}/stock
Authorization: Bearer {{auth_token}}
{"quantity": 0}
HTTP 400
[Asserts]
jsonpath "$.error" == "quantity must be > 0"

POST https://localhost/api/ingredients/{{ingredient_id}}/stock
Authorization: Bearer {{auth_token}}
{"quantity": 1, "unitId": {{milliliter_id}}}
HTTP 400
[Asserts]
jsonpath "$.error" == "unit type is not compatible with the ingredient unit"

POST https://localhost/api/ingredients/{{ingredient_id}}/stock
Authorization: Bearer {{auth_token}}
{"quantity": 1, "unitId": 999999}
HTTP 400
[Asserts]
jsonpath "$.error" == "unit not found"

POST https://localhost/api/ingredients/999999/stock
Authorization: Bearer {{auth_token}}
{"quantity": 1}
HTTP 404
[Asserts]
jsonpath "$.error" == "ingredient not found"

POST https://localhost/api/ingredients/abc/stock
Authorization: Bearer {{auth_token}}
{"quantity": 1}
HTTP 400
[Asserts]
jsonpath "$.error" == "id must be a positive integer"

# Back to the seed value: the rest of the suite does the stock math with it.
PATCH https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
{"stock": 50000}
HTTP 200
[Asserts]
jsonpath "$.stock" == 50000

# The quote answers "who sells me 1000 g of this flour, and for how much":
# the exact 1000 g sack wins (1 package, $2.00, nothing left over) and the
# 5 kg offer ships 4000 g the buyer did not ask for (score 15 + 4000 g x
# $3/kg = 12015).
GET https://localhost/api/inventory/quote?ingredientId={{ingredient_id}}&quantity=1000
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.ingredientId" == {{ingredient_id}}
jsonpath "$.ingredientName" == "HURL Test Flour"
jsonpath "$.needed" == 1000
jsonpath "$.unit" == "g"
jsonpath "$.candidates[0].best" == true
jsonpath "$.candidates[0].id" == {{inventory_a_id}}
jsonpath "$.candidates[0].supplier.name" == "HURL Test Farm"
jsonpath "$.candidates[0].packages" == 1
jsonpath "$.candidates[0].amount" == 1000
jsonpath "$.candidates[0].total" == 2
jsonpath "$.candidates[0].leftover" == 0
jsonpath "$.candidates[0].leftoverValue" == 0
jsonpath "$.candidates[0].score" == 2
jsonpath "$.candidates[1].id" == {{inventory_b_id}}
jsonpath "$.candidates[1].best" == false
jsonpath "$.candidates[1].supplier.name" == "HURL Test Supplier"
jsonpath "$.candidates[1].packages" == 1
jsonpath "$.candidates[1].amount" == 5000
jsonpath "$.candidates[1].total" == 15
jsonpath "$.candidates[1].leftover" == 4000
jsonpath "$.candidates[1].leftoverValue" == 12000
jsonpath "$.candidates[1].score" == 12015

# The quantity can arrive in any compatible unit: 2 kg is read as 2000 g.
GET https://localhost/api/inventory/quote?ingredientId={{ingredient_id}}&quantity=2&unitId={{kilogram_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.needed" == 2000

# Quote validation: quantity, ingredient and unit.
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

GET https://localhost/api/inventory/quote?ingredientId={{ingredient_id}}&quantity=1&unitId=999999
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "unit not found"

GET https://localhost/api/inventory/quote?ingredientId={{ingredient_id}}&quantity=1&unitId={{milliliter_id}}
Authorization: Bearer {{auth_token}}
HTTP 400
[Asserts]
jsonpath "$.error" == "unit type is not compatible with the ingredient unit"

# ------------------------------------------------------------------------------
# 5. Products - create bundles (seed data)
# ------------------------------------------------------------------------------

# POST without code: the backend generates it from its own sequence. The
# price is a cache of the items: the flour line costs 2000 g x 0.002/g =
# 4.00 (the cheapest presentation wins) and the free line costs nothing.
# Every line names the unit its quantity is expressed in (unitId): Gram
# here, the base unit of both ingredients.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Cola",
  "items": [
    {"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 2000, "unitId": {{gram_id}}},
    {"lineType": "ingredient", "ingredientId": {{freebie_id}}, "quantity": 50, "unitId": {{gram_id}}}
  ]
}
HTTP 201
[Captures]
product_a_id: jsonpath "$.id"
product_a_code: jsonpath "$.code"
[Asserts]
jsonpath "$.name" == "HURL Test Cola"
jsonpath "$.code" matches "^[0-9]+$"
jsonpath "$.price" == 4.0
# Derived stock: the flour allows 50000/2000 = 25 bundles, the freebie
# 1000/50 = 20 — the tightest ingredient wins.
jsonpath "$.stock" == 20
jsonpath "$.items[0].lineType" == "ingredient"
jsonpath "$.items[0].ingredientId" == {{ingredient_id}}
jsonpath "$.items[0].ingredientName" == "HURL Test Flour"
jsonpath "$.items[0].quantity" == 2000
jsonpath "$.items[0].unitId" == {{gram_id}}
jsonpath "$.items[0].unitAbbreviation" == "g"
jsonpath "$.items[0].unitPrice" == 0.002
jsonpath "$.items[0].lineTotal" == 4.0
jsonpath "$.items[1].ingredientId" == {{freebie_id}}
jsonpath "$.items[1].ingredientName" == "HURL Test Freebie"
jsonpath "$.items[1].quantity" == 50
jsonpath "$.items[1].unitPrice" == 0
jsonpath "$.items[1].lineTotal" == 0
header "Location" matches "^/api/products/[0-9]+$"

# POST with an explicit code: kept as sent (the sequence moves past it).
# 3000 g x 0.002/g = 6.00. The derived stock is floored: 50000/3000 =
# 16.6666... → 16 (products.stock is INTEGER, rounded down).
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{
  "code": "7777",
  "name": "HURL Test Inca",
  "items": [
    {"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 3000, "unitId": {{gram_id}}}
  ]
}
HTTP 201
[Captures]
product_b_id: jsonpath "$.id"
product_b_code: jsonpath "$.code"
[Asserts]
jsonpath "$.code" == "7777"
jsonpath "$.name" == "HURL Test Inca"
jsonpath "$.price" == 6.0
jsonpath "$.stock" == 16
header "Location" matches "^/api/products/[0-9]+$"

# A bundle of the free line: the price is 0 (price >= 0 is the rule) and
# the stock is 1000/100 = 10.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Zero",
  "items": [
    {"lineType": "ingredient", "ingredientId": {{freebie_id}}, "quantity": 100, "unitId": {{gram_id}}}
  ]
}
HTTP 201
[Captures]
product_zero_id: jsonpath "$.id"
[Asserts]
jsonpath "$.price" == 0
jsonpath "$.stock" == 10

# ------------------------------------------------------------------------------
# 6. Products - create validation errors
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
{"name": "HURL Test Missing Recipe", "items": [{"lineType": "recipe", "recipeId": 999999, "quantity": 1, "unitId": {{gram_id}}}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "recipe not found"

# An ingredient that does not exist.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Missing Ingredient", "items": [{"lineType": "ingredient", "ingredientId": 999999, "quantity": 1, "unitId": {{gram_id}}}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "ingredient not found"

# Every line must name its unit: without it the bundle cannot be priced
# nor consumed.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test No Unit", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "item unitId is required"

# The unit must exist.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Bad Unit", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1, "unitId": 9999999}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "unit not found"

# An ingredient line is measured in a unit of the ingredient's own type:
# flour is MASS and Milliliters are VOLUME, so the line cannot be priced
# nor demand stock.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Wrong Unit Type", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1, "unitId": {{milliliter_id}}}]}
HTTP 400
[Asserts]
jsonpath "$.error" == "ingredient line unit must match the ingredient unit type"

# The stock of a product is derived in the database and read-only in the
# API: the decoder refuses the field in a body, like it refuses price.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test Stock", "stock": 5, "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1, "unitId": {{gram_id}}}]}
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# duplicate name (the check is case-insensitive).
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "hurl test cola", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1, "unitId": {{gram_id}}}]}
HTTP 409
[Asserts]
jsonpath "$.error" == "name already exists"

# duplicate code.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"code": "7777", "name": "HURL Test Dup Code", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1, "unitId": {{gram_id}}}]}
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

# The price is computed from the items and stored on the product; it is
# never part of the body, so the decoder rejects the field outright.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"name": "HURL Test With Price", "price": 3.5, "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]}
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# ------------------------------------------------------------------------------
# 7. Products - list and filters
# ------------------------------------------------------------------------------

# Plain list: every product, ordered by id, each with its items and its
# cached price.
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
jsonpath "$[0].price" == 6.0
jsonpath "$[0].stock" == 16
jsonpath "$[0].items[0].ingredientId" == {{ingredient_id}}
jsonpath "$[0].items[0].lineTotal" == 6.0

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
# 8. Products - get by id
# ------------------------------------------------------------------------------

GET https://localhost/api/products/{{product_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.id" == {{product_a_id}}
jsonpath "$.code" == "{{product_a_code}}"
jsonpath "$.name" == "HURL Test Cola"
jsonpath "$.price" == 4.0
jsonpath "$.stock" == 20
jsonpath "$.items[0].ingredientId" == {{ingredient_id}}
jsonpath "$.items[0].quantity" == 2000
jsonpath "$.items[0].unitId" == {{gram_id}}
jsonpath "$.items[0].unitPrice" == 0.002
jsonpath "$.items[1].ingredientId" == {{freebie_id}}
jsonpath "$.items[1].quantity" == 50
jsonpath "$.items[1].unitPrice" == 0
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
# 9. Products - update (PATCH) and the price cache
# ------------------------------------------------------------------------------

# PATCH replaces the name AND the items wholesale: the code stays as it was
# generated. Growing the flour line to 4000 g reprices the bundle to
# 4000 x 0.002 = 8 and rescales the derived stock to 50000/4000 = 12.5,
# floored to 12.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Inca",
  "items": [
    {"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 4000, "unitId": {{gram_id}}}
  ]
}
HTTP 200
[Asserts]
jsonpath "$.code" == "7777"
jsonpath "$.name" == "HURL Test Inca"
jsonpath "$.price" == 8.0
jsonpath "$.stock" == 12
jsonpath "$.items[0].ingredientId" == {{ingredient_id}}
jsonpath "$.items[0].quantity" == 4000
jsonpath "$.items[0].unitId" == {{gram_id}}
jsonpath "$.items[0].unitPrice" == 0.002
jsonpath "$.items[0].lineTotal" == 8.0

# The price is a cache refreshed server-side: the decoder rejects the field
# in a body.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{"price": 4.25}
HTTP 400
[Asserts]
jsonpath "$.error" startsWith "invalid JSON body"

# The stock is derived the same way and just as read-only: no PATCH may
# write it, only the database trigger does.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{"stock": 5}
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
  "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1, "unitId": {{gram_id}}}]
}
HTTP 409
[Asserts]
jsonpath "$.error" == "name already exists"

# Whitespace-only name.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{
  "name": "   ",
  "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1, "unitId": {{gram_id}}}]
}
HTTP 400
[Asserts]
jsonpath "$.error" == "name is required"

# A bad line inside the replacement.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Inca",
  "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": -1, "unitId": {{gram_id}}}]
}
HTTP 400
[Asserts]
jsonpath "$.error" == "item quantity must be > 0"

# An ingredient that does not exist, inside the replacement.
PATCH https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Inca",
  "items": [{"lineType": "ingredient", "ingredientId": 999999, "quantity": 1, "unitId": {{gram_id}}}]
}
HTTP 400
[Asserts]
jsonpath "$.error" == "ingredient not found"

# Patching a product that does not exist.
PATCH https://localhost/api/products/999999999
Authorization: Bearer {{auth_token}}
{
  "name": "HURL Test Ghost",
  "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1, "unitId": {{gram_id}}}]
}
HTTP 404
[Asserts]
jsonpath "$.error" == "product not found"

# The price cache also follows the catalog: raising the cheapest offer
# of the flour (2.50 for 1000 g = 0.0025/g beats 15.00 for 5000 g = 0.003/g)
# reprices every product that uses it: Cola 2000 x 0.0025 = 5.00, Inca
# 4000 x 0.0025 = 10.00.
PATCH https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
{"price": 2.5}
HTTP 200
[Asserts]
jsonpath "$.price" == 2.5

GET https://localhost/api/products/{{product_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.price" == 5.0

GET https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.price" == 10.0

# Back to 2.00: the cache goes back with it (4.00 and 8.00).
PATCH https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
{"price": 2.0}
HTTP 200
[Asserts]
jsonpath "$.price" == 2.0

GET https://localhost/api/products/{{product_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.price" == 4.0

GET https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.price" == 8.0

# The stock cache follows the ingredient stock the same way: it is a view
# over the ingredients, refreshed by a trigger on every ingredient write.
# 8000 g of flour allows 8000/4000 = 2 Inca and 8000/2000 = 4 Cola (the
# freebie, 1000/50 = 20, is not the limit).
PATCH https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
{"stock": 8000}
HTTP 200
[Asserts]
jsonpath "$.stock" == 8000

GET https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 2

GET https://localhost/api/products/{{product_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 4

# Back to the seed value: the rest of the suite does the math with it.
PATCH https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
{"stock": 50000}
HTTP 200

GET https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 12

# ------------------------------------------------------------------------------
# 10. Sales - create
# ------------------------------------------------------------------------------

# The body total (999) is advisory only: the server recomputes it from the
# items, 2 x 1.5 + 3 x 0.1 = 3.3, rounded to two decimals. The price at
# sale is what the cashier charges, independent of the product price. The
# same transaction spends the stock of the ingredients the bundles consume:
# Cola takes 2 x 2000 g of flour and 2 x 50 g of freebie, Inca 3 x 4000 g
# of flour, so 16000 g of flour and 100 g of freebie leave the stock.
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

# The stock moved with the sale: 50000 - 16000 = 34000 g of flour and
# 1000 - 100 = 900 g of freebie.
GET https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 34000

GET https://localhost/api/ingredients/{{freebie_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 900

# The sale also moved the derived product stock: Cola allows 17 more
# bundles (34000/2000 = 17 flour vs 900/50 = 18 freebie) and Inca
# 34000/4000 = 8.5, floored to 8.
GET https://localhost/api/products/{{product_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 17

GET https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 8

# ------------------------------------------------------------------------------
# 11. Sales - create errors (validation and stock)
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

# A sale the stock cannot cover is rejected as a whole: 10 x Inca needs
# 40000 g of flour and only 34000 g are left.
GET https://localhost/api/sales
Authorization: Bearer {{auth_token}}
HTTP 200
[Captures]
sales_count: jsonpath "$.count"

POST https://localhost/api/sales
Authorization: Bearer {{auth_token}}
{"items": [{"product_id": {{product_b_id}}, "quantity": 10, "price": 1}]}
HTTP 409
[Asserts]
jsonpath "$.error" == "insufficient stock for \"HURL Test Flour\": 34000 g available, 40000 g needed"

# Nothing was registered and no stock moved: the transaction rolled back,
# so the derived product stock did not move either.
GET https://localhost/api/sales
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.count" == {{sales_count}}

GET https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 34000

GET https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 8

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
# 17. Products - bulk import (all-or-nothing)
# ------------------------------------------------------------------------------

# A batch of bundles matched by code: unknown codes are created, known ones
# are updated in place and rows identical to what is stored are skipped.
# Every line carries its unitId like any other bundle line.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{
  "values": [
    {"code": "88801", "name": "HURL Test Import A", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1000, "unitId": {{gram_id}}}]},
    {"code": "88802", "name": "HURL Test Import B", "items": [{"lineType": "ingredient", "ingredientId": {{freebie_id}}, "quantity": 100, "unitId": {{gram_id}}}]}
  ]
}
HTTP 200
[Asserts]
jsonpath "$.imported" == 2
jsonpath "$.updated" == 0
jsonpath "$.skipped" == 0

# The imported bundles are ordinary products: at this point the suite's
# sale has spent 16000 g of flour and 100 g of freebie, so 34000/1000 = 34
# flour bundles and 900/100 = 9 freebie bundles remain possible.
GET https://localhost/api/products?code=88801
Authorization: Bearer {{auth_token}}
HTTP 200
[Captures]
import_a_id: jsonpath "$[0].id"
[Asserts]
jsonpath "$[0].name" == "HURL Test Import A"
jsonpath "$[0].price" == 2.0
jsonpath "$[0].stock" == 34

GET https://localhost/api/products?code=88802
Authorization: Bearer {{auth_token}}
HTTP 200
[Captures]
import_b_id: jsonpath "$[0].id"
[Asserts]
jsonpath "$[0].stock" == 9

# The same codes again: 88801 changed (name and quantity), 88802 is
# identical to what is stored, so it is skipped.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{
  "values": [
    {"code": "88801", "name": "HURL Test Import A2", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 2000, "unitId": {{gram_id}}}]},
    {"code": "88802", "name": "HURL Test Import B", "items": [{"lineType": "ingredient", "ingredientId": {{freebie_id}}, "quantity": 100, "unitId": {{gram_id}}}]}
  ]
}
HTTP 200
[Asserts]
jsonpath "$.imported" == 0
jsonpath "$.updated" == 1
jsonpath "$.skipped" == 1

GET https://localhost/api/products?code=88801
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$[0].name" == "HURL Test Import A2"
jsonpath "$[0].price" == 4.0
jsonpath "$[0].stock" == 17

# All-or-nothing: the second row has no unitId, so the whole batch is
# refused before anything is written — the stored row keeps its name and
# quantity, and the new row was not created either. (Emptiness is asserted
# by name: the fallback code sequence hands out 88803+ on later runs, so a
# generated code can never prove that something was not created.)
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{
  "values": [
    {"code": "88801", "name": "HURL Test Import A3", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 4000, "unitId": {{gram_id}}}]},
    {"code": "12345678", "name": "HURL Test Import C", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1}]}
  ]
}
HTTP 400
[Asserts]
jsonpath "$.error" == "row 2: item unitId is required"

GET https://localhost/api/products?code=88801
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$[0].name" == "HURL Test Import A2"
jsonpath "$[0].items[0].quantity" == 2000

GET https://localhost/api/products?name=HURL%20Test%20Import%20C
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$" isCollection
jsonpath "$[0].id" not exists

# The same code twice inside one file: the second row is refused.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{
  "values": [
    {"code": "88801", "name": "HURL Test Import A2", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 2000, "unitId": {{gram_id}}}]},
    {"code": "88801", "name": "HURL Test Import A2 again", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 2000, "unitId": {{gram_id}}}]}
  ]
}
HTTP 400
[Asserts]
jsonpath "$.error" == "row 2: code 88801 already used by row 1"

# A name another product already owns: 409, nothing written. (The code is
# far from the range the fallback sequence generates, so it can never match
# a product of a previous run.)
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{
  "values": [
    {"code": "12345679", "name": "HURL Test Inca", "items": [{"lineType": "ingredient", "ingredientId": {{ingredient_id}}, "quantity": 1, "unitId": {{gram_id}}}]}
  ]
}
HTTP 409
[Asserts]
jsonpath "$.error" == "row 1: name already exists"

# An empty batch has nothing to do.
POST https://localhost/api/products
Authorization: Bearer {{auth_token}}
{"values": []}
HTTP 400
[Asserts]
jsonpath "$.error" == "products must contain at least one row"

# The imported bundles have no sales, so they are deleted here and the
# cleanup below needs no knowledge of them.
DELETE https://localhost/api/products/{{import_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

DELETE https://localhost/api/products/{{import_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

GET https://localhost/api/products?code=88801
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$[0].id" not exists

# ------------------------------------------------------------------------------
# 18. Cleanup - delete the seed data
# ------------------------------------------------------------------------------

# Deleting the sale removes its items and report too (cascades) and gives
# the ingredients back: 16000 g of flour and 100 g of freebie return.
DELETE https://localhost/api/sales/{{sale_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

GET https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 50000

GET https://localhost/api/ingredients/{{freebie_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 1000

# ...and the derived product stock comes back with them.
GET https://localhost/api/products/{{product_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 20

GET https://localhost/api/products/{{product_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 200
[Asserts]
jsonpath "$.stock" == 12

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

# The ingredients cannot go yet: the offers and the products still use them.
DELETE https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
HTTP 409
[Asserts]
jsonpath "$.error" == "ingredient is used by inventory, a recipe or a product"

DELETE https://localhost/api/ingredients/{{freebie_id}}
Authorization: Bearer {{auth_token}}
HTTP 409
[Asserts]
jsonpath "$.error" == "ingredient is used by inventory, a recipe or a product"

# With the sale gone, the products can be deleted (their lines go with them,
# cascading).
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

# The offers go next (nothing references them but the ingredients).
DELETE https://localhost/api/inventory/{{inventory_a_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

DELETE https://localhost/api/inventory/{{inventory_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

DELETE https://localhost/api/inventory/{{inventory_zero_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

# An offer that is already gone.
DELETE https://localhost/api/inventory/{{inventory_zero_id}}
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "inventory item not found"

# And finally the ingredients: the seed data of the suite is gone.
DELETE https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

GET https://localhost/api/ingredients/{{ingredient_id}}
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "ingredient not found"

DELETE https://localhost/api/ingredients/{{freebie_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

# Then the suppliers: their offers are already deleted, so the cascade has
# nothing left to take.
DELETE https://localhost/api/admin/suppliers/{{supplier_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

DELETE https://localhost/api/admin/suppliers/{{supplier_b_id}}
Authorization: Bearer {{auth_token}}
HTTP 204

DELETE https://localhost/api/admin/suppliers/999999
Authorization: Bearer {{auth_token}}
HTTP 404
[Asserts]
jsonpath "$.error" == "supplier not found"

# The barrel unit is gone with the rest of the throwaway data.
DELETE https://localhost/api/units/{{unit_barrel_id}}
Authorization: Bearer {{auth_token}}
HTTP 204
