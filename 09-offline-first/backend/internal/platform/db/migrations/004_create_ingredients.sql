-- Ingredients are the canonical items recipes point to. Inventory rows are
-- purchase presentations of an ingredient: a price, the amount contained in
-- the package and the unit of that amount.
--
-- An ingredient is always measured in the primary unit of its unit_type, so
-- every presentation and recipe line can convert to it through
-- base_multiplier no matter which compatible unit they use.

CREATE TABLE
  IF NOT EXISTS ingredients (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    unit_id INTEGER NOT NULL,
    CONSTRAINT ingredients_unit_id_fkey FOREIGN KEY (unit_id)
      REFERENCES units (id) ON DELETE RESTRICT
  );

CREATE UNIQUE INDEX IF NOT EXISTS ingredients_name_lower_key
    ON ingredients (lower(name));

CREATE INDEX IF NOT EXISTS ingredients_unit_id_idx ON ingredients (unit_id);
