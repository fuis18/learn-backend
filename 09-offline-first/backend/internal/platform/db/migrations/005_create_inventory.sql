-- Inventory is what the pantry holds: one row per named stock of an
-- ingredient, with the accumulated quantity expressed in the ingredient's
-- own unit.
--
-- Stock is added through POST /api/inventory/{id}/stock: the caller sends a
-- quantity in any unit compatible with the ingredient's unit type and the
-- service converts it to the ingredient's unit before adding (2 kg of rice
-- on a gram-measured ingredient becomes +2000). That accumulated total is
-- the "Quantity / unit" column the inventory page shows, so adding in other
-- units or in the same one always lands on the same number.
--
-- Purchase presentations (package, supplier, package price, packages) do
-- NOT live here anymore: they are what suppliers sell, so they moved to the
-- presentations table in 004_create_suppliers.

CREATE TABLE IF NOT EXISTS inventory (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    ingredient_id INTEGER NOT NULL,
    quantity NUMERIC(12, 4) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT inventory_quantity_nonnegative CHECK (quantity >= 0),
    CONSTRAINT inventory_ingredient_id_fkey FOREIGN KEY (ingredient_id)
        REFERENCES ingredients (id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX IF NOT EXISTS inventory_name_lower_key
    ON inventory (lower(name));

CREATE INDEX IF NOT EXISTS inventory_ingredient_id_idx
    ON inventory (ingredient_id);
