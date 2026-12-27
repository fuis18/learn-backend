CREATE TABLE IF NOT EXISTS product_items (
    id           SERIAL PRIMARY KEY,
    product_id   INTEGER NOT NULL,
    line_type    TEXT NOT NULL,
    ingredient_id INTEGER,
    recipe_id    INTEGER,
    unit_id      INTEGER NOT NULL,
    quantity     NUMERIC(12, 4) NOT NULL DEFAULT 1 CHECK (quantity > 0),
    position     INTEGER NOT NULL,

    CONSTRAINT product_items_product_id_fkey FOREIGN KEY (product_id)
        REFERENCES products (id) ON DELETE CASCADE,
    CONSTRAINT product_items_recipe_id_fkey FOREIGN KEY (recipe_id)
        REFERENCES recipes (id) ON DELETE CASCADE,
    CONSTRAINT product_items_ingredient_id_fkey FOREIGN KEY (ingredient_id)
        REFERENCES ingredients (id) ON DELETE RESTRICT,
    CONSTRAINT product_items_unit_id_fkey FOREIGN KEY (unit_id)
        REFERENCES units (id),

    CONSTRAINT product_items_line_type_check CHECK (line_type IN ('ingredient', 'recipe')),
    CONSTRAINT product_items_ref_check CHECK (
        (line_type = 'recipe' AND recipe_id IS NOT NULL AND ingredient_id IS NULL)
        OR (line_type = 'ingredient' AND ingredient_id IS NOT NULL AND recipe_id IS NULL)
    ),
    CONSTRAINT product_items_quantity_positive CHECK (quantity > 0),
    CONSTRAINT product_items_position_nonnegative CHECK (position >= 0),
    CONSTRAINT product_items_product_position_key UNIQUE (product_id, position)
);

CREATE INDEX IF NOT EXISTS product_items_product_id_idx ON product_items (product_id);
CREATE INDEX IF NOT EXISTS product_items_recipe_id_idx ON product_items (recipe_id);
CREATE INDEX IF NOT EXISTS product_items_ingredient_id_idx ON product_items (ingredient_id);
