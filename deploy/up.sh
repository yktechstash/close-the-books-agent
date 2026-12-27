#!/bin/sh
# Installs the site on this server, or updates it to the code in this folder.
set -eu
cd "$(dirname "$0")"

[ -f .env ] || { echo "Copy .env.example to .env and fill it in first." >&2; exit 1; }
chmod 600 .env
# Amazon's certificates, so the app can tell it is really talking to RDS.
if [ ! -s rds.pem ]; then
  curl -fsS -o rds.pem.new https://truststore.pki.rds.amazonaws.com/global/global-bundle.pem
  mv rds.pem.new rds.pem
fi
docker compose up --build --detach --wait --wait-timeout 300 app web temporal
docker image prune --force >/dev/null
echo "The site is running at https://$(sed -n 's/^SITE_ADDRESS=//p' .env)"
