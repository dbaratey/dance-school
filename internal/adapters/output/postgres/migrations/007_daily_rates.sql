ALTER TABLE subscription_rates
 ADD COLUMN IF NOT EXISTS mode text NOT NULL DEFAULT 'monthly' CHECK(mode IN ('monthly','daily')),
 ADD COLUMN IF NOT EXISTS daily_base bigint NOT NULL DEFAULT 0 CHECK(daily_base>=0),
 ADD COLUMN IF NOT EXISTS daily_per_room bigint NOT NULL DEFAULT 0 CHECK(daily_per_room>=0);

-- Last state on a Moscow date determines whether that day is billable.
CREATE TABLE IF NOT EXISTS subscription_connection_days (
 business text NOT NULL REFERENCES businesses(id),
 day date NOT NULL,
 suspended boolean NOT NULL,
 PRIMARY KEY(business,day)
);
INSERT INTO subscription_connection_days(business,day,suspended)
 SELECT b.id,(now() AT TIME ZONE 'Europe/Moscow')::date,true
 FROM businesses b WHERE suspended AND NOT EXISTS (
   SELECT 1 FROM subscription_connection_days d WHERE d.business=b.id
 ) ON CONFLICT DO NOTHING;
