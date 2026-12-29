CREATE TABLE IF NOT EXISTS platform_sessions (
  token_hash bytea PRIMARY KEY,
  expires timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS platform_session_expiry ON platform_sessions(expires);
