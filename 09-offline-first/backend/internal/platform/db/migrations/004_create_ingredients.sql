-- Ingredients are the canonical items recipes and products point to. They
-- carry the stock, measured in their own unit (always the primary unit of
-- its unit_type: grams, millilitres, units...).
--
-- Inventory rows are purchase offers of an ingredient: a price, the
-- amount contained in the package, the unit of that amount and the supplier
-- that sells it. They are not sellable on their own, so they have no name
-- and no stock of their own.
--
-- An ingredient is always measured in the primary unit of its unit_type, so
-- every offer and recipe line can convert to it through
-- base_multiplier no matter which compatible unit they use.

CREATE TABLE
  IF NOT EXISTS ingredients (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    stock NUMERIC(12, 4) NOT NULL DEFAULT 0,
    unit_id INTEGER NOT NULL,
    CONSTRAINT ingredients_unit_id_fkey FOREIGN KEY (unit_id)
      REFERENCES units (id) ON DELETE RESTRICT,
    CONSTRAINT ingredients_stock_nonnegative CHECK (stock >= 0)
  );

CREATE UNIQUE INDEX IF NOT EXISTS ingredients_name_lower_key
    ON ingredients (lower(name));

CREATE INDEX IF NOT EXISTS ingredients_unit_id_idx ON ingredients (unit_id);
