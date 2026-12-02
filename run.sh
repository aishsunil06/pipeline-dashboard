#!/usr/bin/env bash
# Starts the API and the web dev server together; Ctrl-C stops both.
set -euo pipefail
cd "$(dirname "$0")"

export DATABASE_URL="${DATABASE_URL:-postgres://pipeline:pipeline@127.0.0.1:5432/pipeline}"

(cd server && go run ./cmd/api) &
API=$!
trap 'kill $API 2>/dev/null || true' EXIT

cd web
[ -d node_modules ] || npm install
npm run dev
