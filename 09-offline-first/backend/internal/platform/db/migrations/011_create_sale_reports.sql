CREATE TABLE
  IF NOT EXISTS sale_reports (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sale_id BIGINT NOT NULL UNIQUE,
    reason TEXT NOT NULL,
    -- Review state: pending until an admin approves it (approved).
    status TEXT NOT NULL DEFAULT 'pending'
      CONSTRAINT sale_reports_status_check
        CHECK (status IN ('pending', 'approved')),
    reported_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT sale_reports_sale_id_fkey FOREIGN KEY (sale_id)
      REFERENCES sales (id) ON DELETE CASCADE
  );
