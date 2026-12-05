-- products: sellable bundles (packages). A product is a header (code + name)
-- plus a list of product_items (created in 006), each pointing to a recipe or
-- an inventory presentation. The price is not stored: it is derived as the sum
-- of (unit price × quantity) of its items. 010_create_sale_items references
-- this table, so it must exist before 010 runs.
CREATE SEQUENCE IF NOT EXISTS products_code_seq;

CREATE TABLE IF NOT EXISTS products (
    id    SERIAL PRIMARY KEY,
    code  TEXT NOT NULL DEFAULT (nextval('products_code_seq'))::text,
    name  TEXT NOT NULL,
    CONSTRAINT products_code_key UNIQUE (code)
);

CREATE INDEX IF NOT EXISTS products_name_idx ON products (lower(name));
