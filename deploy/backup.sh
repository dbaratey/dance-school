#!/bin/sh
set -eu
umask 077
cd /var/backups/takt
tmp=$(mktemp .pre-deploy-XXXXXXXX)
trap 'rm -f "$tmp"' EXIT
/usr/sbin/runuser -u postgres -- /usr/bin/pg_dump -Fc takt > "$tmp"
/usr/bin/pg_restore -l "$tmp" > /dev/null
mv "$tmp" "pre-deploy-$(date -u +%Y%m%dT%H%M%S%N).dump"
# Keep the latest ten automatic backups. Leave manual backups alone.
ls -t pre-deploy-*.dump | tail -n +11 | xargs -r rm --
