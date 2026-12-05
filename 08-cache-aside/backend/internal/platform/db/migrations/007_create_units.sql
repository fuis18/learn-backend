CREATE TABLE
  IF NOT EXISTS units (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    abbreviation TEXT NOT NULL,
    base_multiplier NUMERIC(16, 6) NOT NULL DEFAULT 1,
    unit_type TEXT NOT NULL DEFAULT 'OTRO',
    is_primary BOOLEAN NOT NULL DEFAULT false,
    CONSTRAINT units_abbreviation_key UNIQUE (abbreviation),
    CONSTRAINT units_base_multiplier_positive CHECK (base_multiplier > 0),
    CONSTRAINT units_unit_type_check CHECK (
      unit_type IN ('MASA', 'VOLUMEN', 'UNIDADES', 'OTRO')
    )
  );

-- Exactly one primary unit per unit_type: it is the canonical unit (gram,
-- millilitre, unit...) that ingredients are defined in, and every other
-- unit of the type converts to it through base_multiplier.
CREATE UNIQUE INDEX IF NOT EXISTS units_primary_per_type_key
    ON units (unit_type) WHERE is_primary;

INSERT INTO units (name, abbreviation, base_multiplier, unit_type, is_primary)
VALUES
  -- MASA (primary: gramo)
  ('Miligramo', 'mg', 0.001, 'MASA', false),
  ('Gramo', 'g', 1, 'MASA', true),
  ('Kilogramo', 'kg', 1000, 'MASA', false),
  ('Libra', 'lb', 453.59237, 'MASA', false),
  ('Onza', 'oz', 28.349523, 'MASA', false),

  -- VOLUMEN (primary: mililitro)
  ('Mililitro', 'ml', 1, 'VOLUMEN', true),
  ('Litro', 'l', 1000, 'VOLUMEN', false),
  ('Taza', 'taza', 240, 'VOLUMEN', false),
  ('Cucharada', 'cda', 14.786765, 'VOLUMEN', false),
  ('Cucharadita', 'cdta', 4.928922, 'VOLUMEN', false),
  ('Onza líquida', 'oz liq', 29.57353, 'VOLUMEN', false),
  ('Pinta', 'pt', 473.176473, 'VOLUMEN', false),
  ('Cuarto', 'qt', 946.352946, 'VOLUMEN', false),
  ('Galón', 'gal', 3785.411784, 'VOLUMEN', false),
  ('Tablespoon', 'tbsp', 14.786765, 'VOLUMEN', false),
  ('Teaspoon', 'tsp', 4.928922, 'VOLUMEN', false),
  ('Cup', 'cup', 240, 'VOLUMEN', false),
  ('Fluid ounce', 'fl oz', 29.57353, 'VOLUMEN', false),

  -- UNIDADES (primary: unidad)
  ('Unidad', 'u', 1, 'UNIDADES', true),
  ('Pieza', 'pz', 1, 'UNIDADES', false),
  ('Unit', 'unit', 1, 'UNIDADES', false),
  ('Units', 'units', 1, 'UNIDADES', false),
  ('Rebanada', 'reb', 1, 'UNIDADES', false),
  ('Hoja', 'hoja', 1, 'UNIDADES', false),
  ('Rama', 'rama', 1, 'UNIDADES', false),
  ('Puñado', 'puñ', 1, 'UNIDADES', false),
  ('Pieza chica', 'pzc', 1, 'UNIDADES', false),
  ('Pan', 'pan', 1, 'UNIDADES', false),
  ('Molde', 'molde', 1, 'UNIDADES', false),
  ('Bandeja', 'bandeja', 1, 'UNIDADES', false),
  ('Saco', 'saco', 1, 'UNIDADES', false),
  ('Bolsa', 'bolsa', 1, 'UNIDADES', false),
  ('Caja', 'caja', 1, 'UNIDADES', false),
  ('Bidón', 'bidón', 1, 'UNIDADES', false),
  ('Frasco', 'frasco', 1, 'UNIDADES', false),
  ('Lata', 'lata', 1, 'UNIDADES', false),
  ('Docena', 'dte', 12, 'UNIDADES', false),
  ('Dozen', 'docena', 12, 'UNIDADES', false),
  ('Clove', 'clove', 1, 'UNIDADES', false),
  ('Sprig', 'sprig', 1, 'UNIDADES', false),
  ('Pizca', 'pizca', 1, 'UNIDADES', false),
  ('Pinch', 'pinch', 1, 'UNIDADES', false),
  ('Slice', 'slice', 1, 'UNIDADES', false)
ON CONFLICT (abbreviation) DO NOTHING;
