CREATE EXTENSION IF NOT EXISTS btree_gist;
CREATE TABLE IF NOT EXISTS sessions(
 token bytea PRIMARY KEY, phone text NOT NULL, expires timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS businesses(
 id text PRIMARY KEY, owner_phone text NOT NULL, name text NOT NULL, secret text NOT NULL,
 created timestamptz DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS by_owner ON businesses(owner_phone);
CREATE TABLE IF NOT EXISTS rooms(
 id text PRIMARY KEY, business text REFERENCES businesses NOT NULL,
 settings jsonb NOT NULL, created timestamptz DEFAULT clock_timestamp(),
 UNIQUE(business,id)
);
CREATE TABLE IF NOT EXISTS bookings(
 id text PRIMARY KEY, business text NOT NULL, room text NOT NULL,
 day date NOT NULL, start_min int NOT NULL, end_min int NOT NULL,
 customer text NOT NULL, phone text NOT NULL, amount bigint NOT NULL CHECK(amount>0),
 status text NOT NULL CHECK(status IN ('confirmed','paid','cancelled')), version int NOT NULL,
 FOREIGN KEY(business,room) REFERENCES rooms(business,id),
 CHECK(0<=start_min AND start_min<end_min AND end_min<=1440),
 EXCLUDE USING gist(room WITH =, day WITH =, int4range(start_min,end_min,'[)') WITH &&)
 WHERE (status <> 'cancelled')
);
CREATE INDEX IF NOT EXISTS calendar_idx ON bookings(business,day);
CREATE INDEX IF NOT EXISTS client_idx ON bookings(phone,day);
CREATE TABLE IF NOT EXISTS outbox(
 id bigserial PRIMARY KEY, business text REFERENCES businesses NOT NULL, booking text REFERENCES bookings NOT NULL,
 kind text NOT NULL, payload jsonb NOT NULL, attempts int NOT NULL DEFAULT 0, last_error text NOT NULL DEFAULT '',
 created timestamptz NOT NULL DEFAULT now(), next_try timestamptz NOT NULL DEFAULT now(), sent timestamptz
);
CREATE INDEX IF NOT EXISTS pending ON outbox(booking,id) WHERE sent IS NULL;
CREATE TABLE IF NOT EXISTS inbox(
 business text REFERENCES businesses NOT NULL, event_id text NOT NULL, fingerprint text NOT NULL,
 received timestamptz DEFAULT now(), PRIMARY KEY(business,event_id)
);
