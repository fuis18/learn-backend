-- Inventory rows are purchase presentations of an ingredient: a price, the
-- amount contained in the package (package_quantity) and the unit of that
-- amount. Any unit of the ingredient's unit_type can be used; the cheapest
-- price per base unit wins.
--
-- A presentation has no name and no stock: the display name is derived from
-- the ingredient and the package ("Rice — 5 kg") and the stock lives on the
-- ingredient (in its base unit), so buying two packages of the same
-- presentation only bumps ingredients.stock.

CREATE TABLE IF NOT EXISTS inventory (
    id    SERIAL PRIMARY KEY,
    ingredient_id INTEGER NOT NULL,
    package_quantity NUMERIC(12, 4) NOT NULL DEFAULT 1,
    unit_id INTEGER NOT NULL,
    price NUMERIC(10, 2) NOT NULL DEFAULT 0,
    CONSTRAINT inventory_price_nonnegative CHECK (price >= 0),
    CONSTRAINT inventory_package_quantity_positive CHECK (package_quantity > 0),
    CONSTRAINT inventory_ingredient_id_fkey FOREIGN KEY (ingredient_id)
        REFERENCES ingredients (id) ON DELETE RESTRICT,
    CONSTRAINT inventory_unit_id_fkey FOREIGN KEY (unit_id)
        REFERENCES units (id)
);

CREATE INDEX IF NOT EXISTS inventory_ingredient_id_idx
    ON inventory (ingredient_id);

CREATE INDEX IF NOT EXISTS inventory_unit_id_idx ON inventory (unit_id);

-- Cheapest price per base unit (gram, millilitre, unit...) for each
-- ingredient and unit type. Recipes and products convert their quantity to
-- the base unit and multiply by this value.
CREATE OR REPLACE VIEW ingredient_unit_prices AS
SELECT
  i.ingredient_id,
  u.unit_type,
  MIN(i.price / (i.package_quantity * u.base_multiplier)) AS price_per_base_unit
FROM inventory i
JOIN units u ON u.id = i.unit_id
WHERE i.package_quantity > 0
  AND u.base_multiplier > 0
GROUP BY i.ingredient_id, u.unit_type;
