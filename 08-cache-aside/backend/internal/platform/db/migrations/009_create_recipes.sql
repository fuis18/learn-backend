-- Recipes with nested ingredients and steps.
--
-- recipes.total_price is a denormalized cache of the current cost. It is
-- recalculated in the same transaction as every write that can change it
-- (recipe changes, inventory price/unit changes and unit multiplier changes).

CREATE TABLE
  IF NOT EXISTS recipes (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    serving_size INTEGER NOT NULL,
    preparation_time INTEGER NOT NULL DEFAULT 0,
    cooking_time INTEGER NOT NULL DEFAULT 0,
    level TEXT NOT NULL,
    tags TEXT[] NOT NULL DEFAULT '{}',
    total_price NUMERIC(12, 2) NOT NULL DEFAULT 0,
    cost_updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT recipes_serving_size_positive CHECK (serving_size > 0),
    CONSTRAINT recipes_preparation_time_nonnegative CHECK (preparation_time >= 0),
    CONSTRAINT recipes_cooking_time_nonnegative CHECK (cooking_time >= 0),
    CONSTRAINT recipes_level_check CHECK (level IN ('Easy', 'Medium', 'Hard')),
    CONSTRAINT recipes_total_price_nonnegative CHECK (total_price >= 0)
  );

CREATE UNIQUE INDEX IF NOT EXISTS recipes_name_lower_key
    ON recipes (lower(name));

CREATE TABLE
  IF NOT EXISTS recipe_ingredients (
    id SERIAL PRIMARY KEY,
    recipe_id INTEGER NOT NULL,
    inventory_id INTEGER NOT NULL,
    unit_id INTEGER NOT NULL,
    quantity NUMERIC(12, 4) NOT NULL,
    notes TEXT,
    optional BOOLEAN NOT NULL DEFAULT FALSE,
    position INTEGER NOT NULL,
    CONSTRAINT recipe_ingredients_recipe_id_fkey FOREIGN KEY (recipe_id)
      REFERENCES recipes (id) ON DELETE CASCADE,
    CONSTRAINT recipe_ingredients_inventory_id_fkey FOREIGN KEY (inventory_id)
      REFERENCES inventory (id) ON DELETE RESTRICT,
    CONSTRAINT recipe_ingredients_unit_id_fkey FOREIGN KEY (unit_id)
      REFERENCES units (id) ON DELETE RESTRICT,
    CONSTRAINT recipe_ingredients_quantity_positive CHECK (quantity > 0),
    CONSTRAINT recipe_ingredients_position_nonnegative CHECK (position >= 0),
    CONSTRAINT recipe_ingredients_recipe_position_key UNIQUE (recipe_id, position)
  );

CREATE INDEX IF NOT EXISTS recipe_ingredients_inventory_id_idx
    ON recipe_ingredients (inventory_id);

CREATE INDEX IF NOT EXISTS recipe_ingredients_unit_id_idx
    ON recipe_ingredients (unit_id);

CREATE TABLE
  IF NOT EXISTS recipe_steps (
    id SERIAL PRIMARY KEY,
    recipe_id INTEGER NOT NULL,
    step_number INTEGER NOT NULL,
    type TEXT NOT NULL,
    instruction TEXT,
    sub_recipe_id INTEGER,
    duration_min INTEGER,
    notes TEXT,
    CONSTRAINT recipe_steps_recipe_id_fkey FOREIGN KEY (recipe_id)
      REFERENCES recipes (id) ON DELETE CASCADE,
    CONSTRAINT recipe_steps_sub_recipe_id_fkey FOREIGN KEY (sub_recipe_id)
      REFERENCES recipes (id) ON DELETE SET NULL,
    CONSTRAINT recipe_steps_step_number_positive CHECK (step_number > 0),
    CONSTRAINT recipe_steps_type_check CHECK (type IN ('instruction', 'subrecipe')),
    CONSTRAINT recipe_steps_instruction_required CHECK (
      type <> 'instruction'
      OR (instruction IS NOT NULL AND length(btrim(instruction)) > 0)
    ),
    CONSTRAINT recipe_steps_not_self_referencing CHECK (
      sub_recipe_id IS NULL OR sub_recipe_id <> recipe_id
    ),
    CONSTRAINT recipe_steps_duration_nonnegative CHECK (
      duration_min IS NULL OR duration_min >= 0
    ),
    CONSTRAINT recipe_steps_recipe_step_key UNIQUE (recipe_id, step_number)
  );

CREATE INDEX IF NOT EXISTS recipe_steps_sub_recipe_id_idx
    ON recipe_steps (sub_recipe_id);
