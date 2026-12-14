-- products: sellable bundles (packages). A product is a header (code + name)
-- plus a list of product_items (created in 008), each pointing to a recipe or
-- to an ingredient.
--
-- products.price is a denormalized cache of the bundle cost: the sum of
-- (unit price × quantity) of its items. It is recalculated in the same
-- transaction as every write that can change it (product changes, inventory
-- price changes, recipe cost changes and unit multiplier changes), so reads
-- never aggregate. 009_create_sales references this table, so it must exist
-- before 009 runs.
CREATE SEQUENCE IF NOT EXISTS products_code_seq;

CREATE TABLE IF NOT EXISTS products (
    id    SERIAL PRIMARY KEY,
    code  TEXT NOT NULL DEFAULT (nextval('products_code_seq'))::text,
    name  TEXT NOT NULL,
    price NUMERIC(12, 2) NOT NULL DEFAULT 0,
    price_updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT products_price_nonnegative CHECK (price >= 0),
    CONSTRAINT products_code_key UNIQUE (code)
);

CREATE INDEX IF NOT EXISTS products_name_idx ON products (lower(name));
