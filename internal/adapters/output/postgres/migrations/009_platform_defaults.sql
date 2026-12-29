CREATE TABLE IF NOT EXISTS platform_defaults (
  singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
  version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
  mode text NOT NULL CHECK (mode IN ('monthly','daily')),
  monthly_base bigint NOT NULL CHECK (monthly_base BETWEEN 0 AND 100000000),
  monthly_per_room bigint NOT NULL CHECK (monthly_per_room BETWEEN 0 AND 100000000),
  daily_base bigint NOT NULL CHECK (daily_base BETWEEN 0 AND 100000000),
  daily_per_room bigint NOT NULL CHECK (daily_per_room BETWEEN 0 AND 100000000),
  per_booking bigint NOT NULL CHECK (per_booking BETWEEN 0 AND 100000000),
  gift bigint NOT NULL CHECK (gift BETWEEN 0 AND 100000000)
);
INSERT INTO platform_defaults(mode,monthly_base,monthly_per_room,daily_base,daily_per_room,per_booking,gift)
VALUES('monthly',0,0,0,0,2000,10000) ON CONFLICT DO NOTHING;
