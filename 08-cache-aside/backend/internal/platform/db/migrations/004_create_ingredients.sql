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
