CREATE TABLE
  IF NOT EXISTS users (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username TEXT NOT NULL,
    email TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Emails are unique case-insensitively: Ada@example.com and ada@example.com
-- are the same account, so the service can answer a clean 409.
CREATE UNIQUE INDEX IF NOT EXISTS users_email_lower_key ON users (lower(email));
