CREATE TABLE IF NOT EXISTS inventory (
    id    SERIAL PRIMARY KEY,
    name  TEXT NOT NULL,
    price NUMERIC(10, 2) NOT NULL DEFAULT 0,
    stock INTEGER NOT NULL DEFAULT 0,
    unit_id INTEGER NOT NULL,
    CONSTRAINT inventory_price_nonnegative CHECK (price >= 0),
    CONSTRAINT inventory_stock_nonnegative CHECK (stock >= 0),
    CONSTRAINT inventory_unit_id_fkey FOREIGN KEY (unit_id)
        REFERENCES units (id)
);

CREATE UNIQUE INDEX IF NOT EXISTS inventory_name_lower_key
    ON inventory (lower(name));

CREATE INDEX IF NOT EXISTS inventory_unit_id_idx ON inventory (unit_id);
