CREATE TABLE IF NOT EXISTS webhooks(
 id text PRIMARY KEY, business text NOT NULL REFERENCES businesses, name text NOT NULL,
 url text NOT NULL, headers bytea NOT NULL, events text[] NOT NULL,
 enabled boolean NOT NULL, retries int NOT NULL CHECK(retries BETWEEN 0 AND 10),
 delay int NOT NULL CHECK(delay BETWEEN 1 AND 3600),
 version int NOT NULL, created timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(business,id)
);
ALTER TABLE outbox ADD COLUMN IF NOT EXISTS hook_id text;
ALTER TABLE outbox ADD COLUMN IF NOT EXISTS exhausted boolean NOT NULL DEFAULT false;
ALTER TABLE outbox ADD COLUMN IF NOT EXISTS manual boolean NOT NULL DEFAULT false;
ALTER TABLE outbox ALTER COLUMN booking DROP NOT NULL;
CREATE INDEX IF NOT EXISTS hook_queue ON outbox(hook_id,booking,id) WHERE sent IS NULL;
CREATE INDEX IF NOT EXISTS hook_log ON outbox(business,id DESC);
CREATE TABLE IF NOT EXISTS delivery_attempts(
 delivery bigint REFERENCES outbox NOT NULL, attempt int NOT NULL,
 tried_at timestamptz NOT NULL DEFAULT clock_timestamp(), url text NOT NULL,
 code int NOT NULL, response text NOT NULL, error text NOT NULL, manual boolean NOT NULL,
 PRIMARY KEY(delivery,attempt)
);
