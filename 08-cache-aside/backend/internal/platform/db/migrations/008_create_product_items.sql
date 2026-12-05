-- product_items: one line of a product bundle. Each line points to a recipe
-- (a plate) or an inventory presentation (a pack of sodas); exactly one of
-- recipe_id / inventory_id is set, decided by line_type, and the CHECK
-- enforces the pairing. The product price is derived as the sum of
-- (unit price × quantity) of its items, computed in SQL on every read.
--
-- Idempotent: CREATE TABLE IF NOT EXISTS makes it safe to re-run on databases
-- where it was already applied, and a no-op on fresh databases that run every
-- migration in order.
CREATE TABLE IF NOT EXISTS product_items (
    id           SERIAL PRIMARY KEY,
    product_id   INTEGER NOT NULL,
    line_type    TEXT NOT NULL,
    recipe_id    INTEGER,
    inventory_id INTEGER,
    quantity     NUMERIC(12, 4) NOT NULL DEFAULT 1 CHECK (quantity > 0),
    position     INTEGER NOT NULL,

    CONSTRAINT product_items_product_id_fkey FOREIGN KEY (product_id)
        REFERENCES products (id) ON DELETE CASCADE,
    CONSTRAINT product_items_recipe_id_fkey FOREIGN KEY (recipe_id)
        REFERENCES recipes (id) ON DELETE CASCADE,
    CONSTRAINT product_items_inventory_id_fkey FOREIGN KEY (inventory_id)
        REFERENCES inventory (id) ON DELETE CASCADE,

    CONSTRAINT product_items_line_type_check CHECK (line_type IN ('recipe', 'inventory')),
    CONSTRAINT product_items_ref_check CHECK (
        (line_type = 'recipe' AND recipe_id IS NOT NULL AND inventory_id IS NULL)
        OR (line_type = 'inventory' AND inventory_id IS NOT NULL AND recipe_id IS NULL)
    ),
    CONSTRAINT product_items_quantity_positive CHECK (quantity > 0),
    CONSTRAINT product_items_position_nonnegative CHECK (position >= 0),
    CONSTRAINT product_items_product_position_key UNIQUE (product_id, position)
);

CREATE INDEX IF NOT EXISTS product_items_product_id_idx ON product_items (product_id);
