-- Monetary values are in kopecks. Assign defaults once, never replace negotiated rates.
ALTER TABLE subscription_rates ALTER COLUMN per_booking SET DEFAULT 2000;
CREATE TABLE IF NOT EXISTS subscription_gifts (
  business text PRIMARY KEY REFERENCES businesses,
  first_month date NOT NULL,
  amount bigint NOT NULL DEFAULT 10000 CHECK (amount >= 0)
);

WITH granted AS (
  INSERT INTO subscription_gifts(business, first_month)
  SELECT id, date_trunc('month', now() AT TIME ZONE 'Europe/Moscow')::date
  FROM businesses b
  WHERE NOT EXISTS (SELECT 1 FROM subscription_rates r WHERE r.business=b.id)
  ON CONFLICT DO NOTHING
  RETURNING business, first_month
)
INSERT INTO subscription_rates(business, effective, base, per_room)
SELECT business, first_month, 0, 0 FROM granted;
