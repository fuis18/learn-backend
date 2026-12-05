-- Stage 09: admin subdomain — suppliers.
--
-- Suppliers are an admin-only resource (POST/GET from the admin
-- subdomain at /api/admin/suppliers). The schema intentionally mirrors the
-- rest of the catalog (separate id, created_at, no soft-delete yet) so a
-- later iteration can grow CRUD on top without reshaping the table.
--
-- This file is numbered 004 (after ingredients, before inventory 005) so
-- the suppliers table exists when inventory.supplier_id declares its
-- foreign key.
CREATE TABLE
  IF NOT EXISTS suppliers (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL,
    contact_email TEXT NOT NULL,
    phone TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
  );

CREATE INDEX IF NOT EXISTS suppliers_created_at_idx ON suppliers (created_at);
