#!/usr/bin/env bash
# Hook Stop: impede o agente de encerrar com lint/testes vermelhos na parte alterada.
# Exit 2 mantém o agente trabalhando e devolve o stderr a ele.
set -uo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$root"

# Evita loop: se já estamos continuando por causa deste hook, não bloqueia de novo.
if command -v jq >/dev/null && [ "$(jq -r '.stop_hook_active // false')" = "true" ]; then
  exit 0
fi

changed=$(git status --porcelain --untracked-files=all | awk '{print $NF}')
[ -n "$changed" ] || exit 0

out=""
run() { local o; if ! o=$("$@" 2>&1); then out+="\$ ${*}"$'\n'"$(printf '%s' "$o" | tail -n 60)"$'\n\n'; fi; }

if grep -q '^api/db/queries/' <<<"$changed"; then run scripts/check-tenancy.sh; fi
if grep -q '^api/db/migrations/' <<<"$changed"; then run scripts/check-migrations.sh; fi
if grep -qE '^api/db/(queries|migrations)/|^api/sqlc\.yaml' <<<"$changed"; then run scripts/check-sqlc-drift.sh; fi

if [ -f api/go.mod ] && grep -q '^api/.*\.go$' <<<"$changed"; then
  pkgs=$(grep '^api/.*\.go$' <<<"$changed" | sed 's#^api/#./#' | xargs -n1 dirname | sort -u |
    while read -r d; do [ -d "api/$d" ] && echo "$d"; done | tr '\n' ' ')
  [ -n "$pkgs" ] || pkgs="./..."
  run bash -c "cd api && go build ./... && go vet $pkgs"
  if command -v golangci-lint >/dev/null; then run bash -c "cd api && golangci-lint run $pkgs"; fi
  run bash -c "cd api && go test $pkgs"
fi

if [ -f web/package.json ] && [ -d web/node_modules ] && grep -qE '^web/' <<<"$changed"; then
  run bash -c "cd web && npm run --silent lint"
  run bash -c "cd web && CI=1 npm run --silent test"
fi

if [ -n "$out" ]; then
  printf 'Verificações falhando na parte alterada (AGENTS.md §13). Corrija antes de encerrar:\n\n%s' "$out" >&2
  exit 2
fi
exit 0
