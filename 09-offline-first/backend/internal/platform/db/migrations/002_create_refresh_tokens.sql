-- Stage 09: rotating refresh tokens.
--
-- One row per active refresh token. Only the SHA-256 of the cookie token
-- is stored: a leaked database dump cannot be replayed as a valid
-- refresh. rotated_from records the previous token this one rotated from
-- (NULL for the first token in a session), kept for forensic queries; it
-- does not affect lookups, which are keyed by token_hash.
CREATE TABLE
  IF NOT EXISTS refresh_tokens (
    token_hash BYTEA PRIMARY KEY,
    user_id BIGINT NOT NULL,
    rotated_from BYTEA,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT refresh_tokens_user_id_fkey FOREIGN KEY (user_id)
      REFERENCES users (id) ON DELETE CASCADE
  );

CREATE INDEX IF NOT EXISTS refresh_tokens_user_id_idx ON refresh_tokens (user_id);
CREATE INDEX IF NOT EXISTS refresh_tokens_expires_at_idx ON refresh_tokens (expires_at);
