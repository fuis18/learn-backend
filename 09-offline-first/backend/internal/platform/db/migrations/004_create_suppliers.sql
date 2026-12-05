-- Stage 09: admin subdomain — suppliers and their presentations.
--
-- Suppliers are an admin-only resource (POST/GET from the admin
-- subdomain at /api/admin/suppliers). The schema intentionally mirrors the
-- rest of the catalog (separate id, created_at, no soft-delete yet) so a
-- later iteration can grow CRUD on top without reshaping the table.
--
-- Presentations live here too: a presentation is what a supplier sells of an
-- ingredient — how much of it a package contains (package_quantity, in any
-- unit compatible with the ingredient's unit type) and the price of that
-- package. Stock is tracked on the inventory table (005), not here: a
-- presentation is an offer, the inventory is what is actually in the pantry.
--
-- This file is numbered 004 (after ingredients, before inventory 005) so the
-- referenced tables exist when the foreign keys resolve.
CREATE TABLE
  IF NOT EXISTS suppliers (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL,
    contact_email TEXT NOT NULL,
    phone TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
  );

CREATE INDEX IF NOT EXISTS suppliers_created_at_idx ON suppliers (created_at);

CREATE TABLE
  IF NOT EXISTS presentations (
    id SERIAL PRIMARY KEY,
    supplier_id BIGINT NOT NULL,
    ingredient_id INTEGER NOT NULL,
    unit_id INTEGER NOT NULL,
    package_quantity NUMERIC(12, 4) NOT NULL DEFAULT 1,
    price NUMERIC(10, 2) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT presentations_package_quantity_positive CHECK (package_quantity > 0),
    CONSTRAINT presentations_price_nonnegative CHECK (price >= 0),
    CONSTRAINT presentations_supplier_id_fkey FOREIGN KEY (supplier_id)
      REFERENCES suppliers (id) ON DELETE CASCADE,
    CONSTRAINT presentations_ingredient_id_fkey FOREIGN KEY (ingredient_id)
      REFERENCES ingredients (id) ON DELETE RESTRICT,
    CONSTRAINT presentations_unit_id_fkey FOREIGN KEY (unit_id)
      REFERENCES units (id)
  );

CREATE INDEX IF NOT EXISTS presentations_supplier_id_idx
  ON presentations (supplier_id);

CREATE INDEX IF NOT EXISTS presentations_ingredient_id_idx
  ON presentations (ingredient_id);

CREATE INDEX IF NOT EXISTS presentations_unit_id_idx ON presentations (unit_id);

-- best_presentation_line_cost is the single place that decides how much a
-- recipe line (or a product line) of an ingredient costs.
--
-- The rule, in one sentence: buy the presentation whose package is the
-- closest one that still covers what is needed (a big recipe takes the big
-- presentation, a small recipe takes the small one) and pay it
-- proportionally to what is used — the leftover is never charged.
--
-- Inputs:
--   p_ingredient_id  the ingredient the line uses
--   p_unit_type      the unit type the line's quantity converts to
--   p_needed_base    how much the line needs, in the base unit of that type
--
-- Output: one row (or none when the ingredient has no presentation in a
-- compatible unit): the chosen presentation with
--   package_base  the package size in the base unit
--   line_cost     price * needed / package_base
--
-- The ORDER BY encodes the rule:
--   1. covering packages first ((package_base >= needed) DESC),
--   2. among them the smallest (the closest to needed without falling
--      short); when nothing covers, the biggest one available (a big
--      recipe buys several packages),
--   3. same size, the cheapest price wins — the best bidder.
CREATE
  OR REPLACE FUNCTION best_presentation_line_cost (
    p_ingredient_id INTEGER,
    p_unit_type TEXT,
    p_needed_base NUMERIC
  ) RETURNS TABLE (
    presentation_id INTEGER,
    supplier_id BIGINT,
    price NUMERIC,
    package_base NUMERIC,
    line_cost NUMERIC
  ) LANGUAGE sql STABLE AS $$
    SELECT
      pr.id,
      pr.supplier_id,
      pr.price,
      pr.package_quantity * pu.base_multiplier,
      pr.price * p_needed_base / NULLIF(pr.package_quantity * pu.base_multiplier, 0)
    FROM presentations pr
    JOIN units pu ON pu.id = pr.unit_id
    WHERE pr.ingredient_id = p_ingredient_id
      AND pu.unit_type = p_unit_type
      AND pr.package_quantity > 0
      AND pu.base_multiplier > 0
    ORDER BY
      (pr.package_quantity * pu.base_multiplier) >= p_needed_base DESC,
      CASE
        WHEN (pr.package_quantity * pu.base_multiplier) >= p_needed_base
          THEN pr.package_quantity * pu.base_multiplier
        ELSE -(pr.package_quantity * pu.base_multiplier)
      END ASC,
      pr.price ASC
    LIMIT 1
  $$;
