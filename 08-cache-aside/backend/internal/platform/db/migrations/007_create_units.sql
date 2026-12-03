CREATE TABLE
  IF NOT EXISTS units (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    abbreviation TEXT NOT NULL,
    base_multiplier NUMERIC(16, 6) NOT NULL DEFAULT 1,
    unit_type TEXT NOT NULL DEFAULT 'OTRO',
    CONSTRAINT units_abbreviation_key UNIQUE (abbreviation),
    CONSTRAINT units_base_multiplier_positive CHECK (base_multiplier > 0),
    CONSTRAINT units_unit_type_check CHECK (
      unit_type IN ('MASA', 'VOLUMEN', 'UNIDADES', 'OTRO')
    )
  );

INSERT INTO units (name, abbreviation, base_multiplier, unit_type)
VALUES
  -- MASA (base: gramo)
  ('Miligramo', 'mg', 0.001, 'MASA'),
  ('Gramo', 'g', 1, 'MASA'),
  ('Kilogramo', 'kg', 1000, 'MASA'),
  ('Libra', 'lb', 453.59237, 'MASA'),
  ('Onza', 'oz', 28.349523, 'MASA'),

  -- VOLUMEN (base: mililitro)
  ('Mililitro', 'ml', 1, 'VOLUMEN'),
  ('Litro', 'l', 1000, 'VOLUMEN'),
  ('Taza', 'taza', 240, 'VOLUMEN'),
  ('Cucharada', 'cda', 14.786765, 'VOLUMEN'),
  ('Cucharadita', 'cdta', 4.928922, 'VOLUMEN'),
  ('Onza líquida', 'oz liq', 29.57353, 'VOLUMEN'),
  ('Pinta', 'pt', 473.176473, 'VOLUMEN'),
  ('Cuarto', 'qt', 946.352946, 'VOLUMEN'),
  ('Galón', 'gal', 3785.411784, 'VOLUMEN'),
  ('Tablespoon', 'tbsp', 14.786765, 'VOLUMEN'),
  ('Teaspoon', 'tsp', 4.928922, 'VOLUMEN'),
  ('Cup', 'cup', 240, 'VOLUMEN'),
  ('Fluid ounce', 'fl oz', 29.57353, 'VOLUMEN'),

  -- UNIDADES (base: unidad)
  ('Unidad', 'u', 1, 'UNIDADES'),
  ('Pieza', 'pz', 1, 'UNIDADES'),
  ('Unit', 'unit', 1, 'UNIDADES'),
  ('Units', 'units', 1, 'UNIDADES'),
  ('Rebanada', 'reb', 1, 'UNIDADES'),
  ('Hoja', 'hoja', 1, 'UNIDADES'),
  ('Rama', 'rama', 1, 'UNIDADES'),
  ('Puñado', 'puñ', 1, 'UNIDADES'),
  ('Pieza chica', 'pzc', 1, 'UNIDADES'),
  ('Pan', 'pan', 1, 'UNIDADES'),
  ('Molde', 'molde', 1, 'UNIDADES'),
  ('Bandeja', 'bandeja', 1, 'UNIDADES'),
  ('Saco', 'saco', 1, 'UNIDADES'),
  ('Bolsa', 'bolsa', 1, 'UNIDADES'),
  ('Caja', 'caja', 1, 'UNIDADES'),
  ('Bidón', 'bidón', 1, 'UNIDADES'),
  ('Frasco', 'frasco', 1, 'UNIDADES'),
  ('Lata', 'lata', 1, 'UNIDADES'),
  ('Docena', 'dte', 12, 'UNIDADES'),
  ('Dozen', 'docena', 12, 'UNIDADES'),
  ('Clove', 'clove', 1, 'UNIDADES'),
  ('Sprig', 'sprig', 1, 'UNIDADES'),
  ('Pizca', 'pizca', 1, 'UNIDADES'),
  ('Pinch', 'pinch', 1, 'UNIDADES'),
  ('Slice', 'slice', 1, 'UNIDADES')
ON CONFLICT (abbreviation) DO NOTHING;

