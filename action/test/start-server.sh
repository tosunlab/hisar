#!/usr/bin/env bash
# Prepares the action's end-to-end test: starts hisar-server on an empty database, signs up an account, stores three
# test secrets in its shared vault Deploy (item "ci") and creates a service account that reads Deploy. The server keeps
# running after the script ends, for the job's later steps.
#
# Usage: start-server.sh <directory with hisar and hisar-server> <work directory> <seed>
# Environment: HISAR_DATABASE_URL (an empty, disposable database). The seed makes the secrets unique to the run:
# API_TOKEN=tok%25-<seed>-api, PRIVATE_KEY=four lines, two with the seed, DB_PASSWORD=db-<seed>. Prints the token on the
# last line of stdout and nothing else: no secret value is ever printed.
set -euo pipefail

bin=$(cd "${1:?usage: start-server.sh <bin> <work> <seed>}" && pwd)
work=${2:?}
seed=${3:?}
: "${HISAR_DATABASE_URL:?set HISAR_DATABASE_URL to an empty database}"
mkdir -p "$work"
port=${HISAR_ACTION_TEST_PORT:-18181}
export HISAR_PUBLIC_URL=http://127.0.0.1:$port HISAR_SECRETS_FILE=$work/secrets.json HISAR_AUTH_BURST=1000
export HISAR_STANDALONE=1 HISAR_NO_LAUNCH=1 HISAR_STATE=$work/account.json

nohup "$bin/hisar-server" serve -addr "127.0.0.1:$port" >"$work/server.log" 2>&1 &
echo $! >"$work/server.pid"
curl -sf --retry 30 --retry-all-errors --retry-delay 1 "$HISAR_PUBLIC_URL/healthz" >/dev/null

password='correct horse battery'
invite=$("$bin/hisar-server" invite --email ci@example.com </dev/null | tail -1)
printf 'ci@example.com\nCI\n%s\n%s\n' "$password" "$password" |
  HISAR_SECRET_KEY=- "$bin/hisar" signup -y -o "$work/emergency-kit.pdf" "$invite" 2>"$work/signup.txt" >/dev/null
HISAR_SECRET_KEY=$(grep -oE 'H1-[0-9A-Z-]+' "$work/signup.txt")
export HISAR_SECRET_KEY
hisar() { printf '%s\n' "$password" | "$bin/hisar" "$@"; }

hisar vault-create Deploy >/dev/null 2>&1
# hisar import stores a .env file's secret-looking values in an item and rewrites the file to references.
cat >"$work/secrets.env" <<EOF
API_TOKEN=tok%25-$seed-api
PRIVATE_KEY="-----BEGIN HISAR TEST KEY-----\nk1-$seed\nk2-$seed\n-----END HISAR TEST KEY-----"
DB_PASSWORD=db-$seed
EOF
hisar import "$work/secrets.env" --vault Deploy --item ci -y >/dev/null 2>&1
grep -q "$seed" "$work/secrets.env" && { echo "hisar import left a value in the file" >&2; exit 1; }
rm -f "$work/secrets.env"
hisar service-account create "GitHub Action test" -v Deploy --expires-in 1 2>"$work/service-account.txt" | tail -1
