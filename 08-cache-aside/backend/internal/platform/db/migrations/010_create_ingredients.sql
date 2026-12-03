-- Ingredients are the canonical items recipes point to. Inventory rows become
-- purchase presentations of an ingredient: a price, the amount contained in
-- the package and the unit of that amount.
--
-- ingredient_unit_prices derives the cheapest price per base unit of a
-- unit_type for each ingredient. Costs are calculated from that view, so the
-- cheapest presentation of an ingredient wins without storing a duplicated
-- price on the ingredient row.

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

-- Backfill: every existing inventory row becomes its own ingredient, keeping
-- the current unit. Existing inventory rows are then presentations of that
-- ingredient with package_quantity = 1, so their prices keep their old meaning
-- (price per unit).
INSERT INTO ingredients (name, unit_id)
SELECT name, unit_id FROM inventory;

ALTER TABLE inventory
  ADD COLUMN IF NOT EXISTS ingredient_id INTEGER,
  ADD COLUMN IF NOT EXISTS package_quantity NUMERIC(12, 4) NOT NULL DEFAULT 1;

UPDATE inventory i
SET ingredient_id = ing.id
FROM ingredients ing
WHERE lower(ing.name) = lower(i.name)
  AND i.ingredient_id IS NULL;

ALTER TABLE inventory
  ALTER COLUMN ingredient_id SET NOT NULL;

ALTER TABLE inventory
  ADD CONSTRAINT inventory_ingredient_id_fkey FOREIGN KEY (ingredient_id)
    REFERENCES ingredients (id) ON DELETE RESTRICT,
  ADD CONSTRAINT inventory_package_quantity_positive CHECK (package_quantity > 0);

CREATE INDEX IF NOT EXISTS inventory_ingredient_id_idx
    ON inventory (ingredient_id);

-- Recipe lines now point to the ingredient, not to a specific presentation.
ALTER TABLE recipe_ingredients
  ADD COLUMN IF NOT EXISTS ingredient_id INTEGER;

UPDATE recipe_ingredients ri
SET ingredient_id = i.ingredient_id
FROM inventory i
WHERE i.id = ri.inventory_id
  AND ri.ingredient_id IS NULL;

ALTER TABLE recipe_ingredients
  ALTER COLUMN ingredient_id SET NOT NULL;

ALTER TABLE recipe_ingredients
  DROP CONSTRAINT IF EXISTS recipe_ingredients_inventory_id_fkey;

DROP INDEX IF EXISTS recipe_ingredients_inventory_id_idx;

ALTER TABLE recipe_ingredients
  DROP COLUMN IF EXISTS inventory_id;

ALTER TABLE recipe_ingredients
  ADD CONSTRAINT recipe_ingredients_ingredient_id_fkey FOREIGN KEY (ingredient_id)
    REFERENCES ingredients (id) ON DELETE RESTRICT;

CREATE INDEX IF NOT EXISTS recipe_ingredients_ingredient_id_idx
    ON recipe_ingredients (ingredient_id);

-- Cheapest price per base unit (gram, millilitre, unit...) for each
-- ingredient and unit type. Recipes convert their quantity to the base unit
-- and multiply by this value.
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
