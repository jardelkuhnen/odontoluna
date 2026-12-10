#!/usr/bin/env bash
# Hook PostToolUse (Edit|Write|MultiEdit): verificação rápida do arquivo alterado.
# Exit 2 devolve o stderr ao agente para correção imediata.
set -uo pipefail

command -v jq >/dev/null || exit 0
root="$(cd "$(dirname "$0")/../.." && pwd)"
file=$(jq -r '.tool_input.file_path // empty')
[ -n "$file" ] && [ -f "$file" ] || exit 0
rel="${file#"$root"/}"

out=""
run() { local o; if ! o=$("$@" 2>&1); then out+="\$ ${*}"$'\n'"$o"$'\n'; fi; }

case "$rel" in
  api/db/queries/*.sql)
    run "$root/scripts/check-tenancy.sh" "$rel" ;;
  api/db/migrations/*.sql)
    run "$root/scripts/check-migrations.sh" "$rel" ;;
  api/*.go)
    if [ -n "$(gofmt -l "$file" 2>/dev/null)" ]; then
      out+="gofmt: $rel não está formatado (rode gofmt -w)"$'\n'
    fi
    if [ -f "$root/api/go.mod" ]; then
      pkg="./$(dirname "${rel#api/}")"
      # vxlint (ADR 0017): go vet + depguard, staticcheck, errcheck e unused
      # do pacote, com a tag integration. Sem ele instalado, só go vet.
      vx=$(command -v vxlint || echo "$(go env GOPATH)/bin/vxlint")
      if [ -x "$vx" ]; then
        run bash -c "cd '$root/api' && '$vx' '$pkg'"
      else
        run bash -c "cd '$root/api' && go vet '$pkg'"
      fi
    fi ;;
  web/*.ts|web/*.vue)
    if [ -x "$root/web/node_modules/.bin/eslint" ]; then
      run bash -c "cd '$root/web' && node_modules/.bin/eslint '${rel#web/}'"
    fi ;;
esac

if [ -n "$out" ]; then
  printf '%s' "$out" >&2
  exit 2
fi
exit 0
