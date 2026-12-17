#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 2 ]]; then
  echo "usage: $0 <expected-version> <command...>" >&2
  exit 2
fi

expected_version="$1"
shift
cmd=("$@")
work="$(mktemp -d)"
pid=""

cleanup() {
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT

cd "$work"
"${cmd[@]}" --version | tee version.txt
grep -F "dfcli version ${expected_version}" version.txt
"${cmd[@]}" init --demo=livescores
"${cmd[@]}" adr list >/dev/null
"${cmd[@]}" adr lint --strict >/dev/null
"${cmd[@]}" export site --out public/adr --status all --summaries off >/dev/null
test -f public/adr/index.html

DF_SECRET_STORE=memory "${cmd[@]}" web --no-browser -p 43199 > web.log 2>&1 &
pid=$!
healthy=0
for _ in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:43199/api/health >/dev/null; then
    healthy=1
    break
  fi
  if ! kill -0 "$pid" 2>/dev/null; then
    cat web.log >&2
    exit 1
  fi
  sleep 1
done
if [[ "$healthy" -ne 1 ]]; then
  cat web.log >&2
  exit 1
fi
curl -fsS http://127.0.0.1:43199/api/health
echo

echo "Smoke passed for version ${expected_version}"
