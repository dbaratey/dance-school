#!/bin/sh
# Use the same isolated database and key directory as check_api.py.
set -eu
cd "$(dirname "$0")/.."
if ! printf '%s\n' "${TEST_DATABASE_URL:-}" | grep -Eq '(dbname=|/)[a-zA-Z0-9_]*(test|qa)[a-zA-Z0-9_]*(\?| |$)'; then
  echo 'Set TEST_DATABASE_URL to a separate QA database with test or qa in its name.' >&2
  exit 1
fi
export PLATFORM_ADMIN_KEY="$(node -p "require('node:crypto').randomBytes(32).toString('hex')")"
export DATABASE_URL="$TEST_DATABASE_URL" DEMO=0
export ADDR=127.0.0.1:18864 CRM_ADDR=127.0.0.1:18865
export TAKT_URL="http://$ADDR" CRM_URL="http://$CRM_ADDR/events" CRM_KEY=qa-stub
cd .local/qa
./crm >ui-crm.log 2>&1 &
crm_pid=$!
./takt >ui-app.log 2>&1 &
app_pid=$!
trap 'kill "$app_pid" "$crm_pid" 2>/dev/null || true' EXIT
sleep 1
kill -0 "$app_pid" "$crm_pid" || { cat ui-crm.log ui-app.log; exit 1; }
cd ../../web
node tests/webhooks.mjs >../.local/qa/hooks-ui.log 2>&1 || { cat ../.local/qa/hooks-ui.log; exit 1; }
cat ../.local/qa/hooks-ui.log
node tests/smoke.mjs >../.local/qa/ui.log 2>&1 || { cat ../.local/qa/ui.log; exit 1; }
cat ../.local/qa/ui.log
node tests/live.mjs >../.local/qa/live-ui.log 2>&1 || { cat ../.local/qa/live-ui.log; exit 1; }
cat ../.local/qa/live-ui.log
node tests/selection.mjs >../.local/qa/selection-ui.log 2>&1 || { cat ../.local/qa/selection-ui.log; exit 1; }
cat ../.local/qa/selection-ui.log
node tests/drag.mjs >../.local/qa/drag-ui.log 2>&1 || { cat ../.local/qa/drag-ui.log; exit 1; }
cat ../.local/qa/drag-ui.log
node tests/settings.mjs >../.local/qa/settings-ui.log 2>&1 || { cat ../.local/qa/settings-ui.log; exit 1; }
cat ../.local/qa/settings-ui.log
node tests/platform.mjs >../.local/qa/platform-ui.log 2>&1 || { cat ../.local/qa/platform-ui.log; exit 1; }
cat ../.local/qa/platform-ui.log
node tests/defaults.mjs >../.local/qa/defaults-ui.log 2>&1 || { cat ../.local/qa/defaults-ui.log; exit 1; }
cat ../.local/qa/defaults-ui.log
