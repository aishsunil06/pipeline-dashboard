#!/usr/bin/env bash
# Starts both halves of the dashboard and stops them together on Ctrl-C.
set -euo pipefail
cd "$(dirname "$0")"
python3 api/server.py "$@" &
API=$!
trap 'kill $API 2>/dev/null || true' EXIT
cd web
[ -d node_modules ] || npm install
npm run dev
