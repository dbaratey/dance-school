CREATE TABLE IF NOT EXISTS subscription_bank_accounts (
  business text PRIMARY KEY REFERENCES businesses(id),
  details jsonb NOT NULL
);
