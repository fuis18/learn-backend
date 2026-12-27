CREATE TABLE
  IF NOT EXISTS sales (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    date TIMESTAMP NOT NULL DEFAULT NOW(),
    total NUMERIC(12, 2) NOT NULL
  );

CREATE TABLE
  IF NOT EXISTS sales_items (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sale_id BIGINT NOT NULL,
    product_id INTEGER NOT NULL,
    price_at_sale NUMERIC(12, 2) NOT NULL CHECK (price_at_sale >= 0),
    quantity INTEGER NOT NULL DEFAULT 0 CHECK (quantity > 0),

    CONSTRAINT sales_items_sale_id_fkey FOREIGN KEY (sale_id)
      REFERENCES sales (id) ON DELETE CASCADE,

    CONSTRAINT sales_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES products (id)
  );

CREATE UNIQUE INDEX IF NOT EXISTS idx_sale_product ON sales_items (sale_id, product_id);
