#!/bin/sh
# Native development on macOS/Linux. Only a private Unix socket is opened by Postgres.
set -eu
cd "$(dirname "$0")/.."
mkdir -p .local
chmod 700 .local
if [ ! -x .local/takt ] || [ ! -x .local/crm ] || [ ! -f web/dist/index.html ]; then
  make build
fi
if [ ! -f .local/data/PG_VERSION ]; then
  initdb -D "$PWD/.local/data" --locale=C -E UTF8 --auth-local=trust --auth-host=scram-sha-256 -U studio
fi
if ! pg_ctl -D "$PWD/.local/data" status >/dev/null; then
  pg_ctl -D "$PWD/.local/data" -l "$PWD/.local/pg.log" -o "-k '$PWD/.local' -h '' -p 55439" start
fi
export DATABASE_URL="host='$PWD/.local' port=55439 user=studio dbname=postgres sslmode=disable"
export DEMO="${DEMO:-1}"
.local/crm >>.local/crm.log 2>&1 &
crm_pid=$!
trap 'kill "$crm_pid" 2>/dev/null || true' EXIT
.local/takt
