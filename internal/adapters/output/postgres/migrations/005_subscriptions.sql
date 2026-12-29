ALTER TABLE businesses ADD COLUMN IF NOT EXISTS suspended boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS subscription_version bigint NOT NULL DEFAULT 1;
CREATE TABLE IF NOT EXISTS subscription_rates (
  business text NOT NULL REFERENCES businesses, effective date NOT NULL,
  base bigint NOT NULL CHECK(base>=0), per_room bigint NOT NULL CHECK(per_room>=0),
  per_booking bigint NOT NULL CHECK(per_booking>=0),
  PRIMARY KEY(business,effective)
);
CREATE TABLE IF NOT EXISTS subscription_payments (
  id text PRIMARY KEY, business text NOT NULL REFERENCES businesses, period date NOT NULL,
  amount bigint NOT NULL CHECK(amount>0), note text NOT NULL,
  recorded timestamptz NOT NULL DEFAULT clock_timestamp(), voided timestamptz
);
CREATE INDEX IF NOT EXISTS subscription_ledger ON subscription_payments(business,period,recorded);
