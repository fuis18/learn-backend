CREATE TABLE
  IF NOT EXISTS units (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    abbreviation TEXT NOT NULL,
    base_multiplier NUMERIC(16, 6) NOT NULL DEFAULT 1,
    unit_type TEXT NOT NULL DEFAULT 'OTHER',
    is_primary BOOLEAN NOT NULL DEFAULT false,
    CONSTRAINT units_abbreviation_key UNIQUE (abbreviation),
    CONSTRAINT units_base_multiplier_positive CHECK (base_multiplier > 0),
    CONSTRAINT units_unit_type_check CHECK (
      unit_type IN ('MASS', 'VOLUME', 'UNITS', 'OTHER')
    )
  );

CREATE UNIQUE INDEX IF NOT EXISTS units_primary_per_type_key
    ON units (unit_type) WHERE is_primary;

INSERT INTO units (name, abbreviation, base_multiplier, unit_type, is_primary)
VALUES
  ('Milligram', 'mg', 0.001, 'MASS', false),
  ('Gram', 'g', 1, 'MASS', true),
  ('Kilogram', 'kg', 1000, 'MASS', false),
  ('Pound', 'lb', 453.59237, 'MASS', false),
  ('Ounce', 'oz', 28.349523, 'MASS', false),
  ('Milliliter', 'ml', 1, 'VOLUME', true),
  ('Liter', 'l', 1000, 'VOLUME', false),
  ('Tablespoon', 'tbsp', 14.786765, 'VOLUME', false),
  ('Teaspoon', 'tsp', 4.928922, 'VOLUME', false),
  ('Cup', 'cup', 240, 'VOLUME', false),
  ('Fluid ounce', 'fl oz', 29.57353, 'VOLUME', false),
  ('Pint', 'pt', 473.176473, 'VOLUME', false),
  ('Quart', 'qt', 946.352946, 'VOLUME', false),
  ('Gallon', 'gal', 3785.411784, 'VOLUME', false),
  ('Unit', 'unit', 1, 'UNITS', true),
  ('Piece', 'piece', 1, 'UNITS', false),
  ('Small piece', 'small piece', 1, 'UNITS', false),
  ('Slice', 'slice', 1, 'UNITS', false),
  ('Leaf', 'leaf', 1, 'UNITS', false),
  ('Sprig', 'sprig', 1, 'UNITS', false),
  ('Handful', 'handful', 1, 'UNITS', false),
  ('Loaf', 'loaf', 1, 'UNITS', false),
  ('Mold', 'mold', 1, 'UNITS', false),
  ('Tray', 'tray', 1, 'UNITS', false),
  ('Sack', 'sack', 1, 'UNITS', false),
  ('Bag', 'bag', 1, 'UNITS', false),
  ('Box', 'box', 1, 'UNITS', false),
  ('Jug', 'jug', 1, 'UNITS', false),
  ('Jar', 'jar', 1, 'UNITS', false),
  ('Can', 'can', 1, 'UNITS', false),
  ('Dozen', 'dozen', 12, 'UNITS', false),
  ('Clove', 'clove', 1, 'UNITS', false),
  ('Pinch', 'pinch', 1, 'UNITS', false);

