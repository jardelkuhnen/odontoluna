#!/usr/bin/env bash
# Verificação do projeto chamada pelo hook Stop do plugin dev-harness
# (stop-gate). Também roda à mão na raiz: scripts/verify.sh
#
# Considera o diff da branch inteira contra a base ($VERIFY_BASE_REF, padrão
# origin/develop) mais as mudanças locais (staged, unstaged e untracked) e
# roda só as checagens da parte alterada (AGENTS.md §13):
#   api/db/queries                  -> check-tenancy.sh
#   api/db/migrations               -> check-migrations.sh (com BASE_REF)
#   queries, migrations, sqlc.yaml  -> check-sqlc-drift.sh
#   api/**/*.go                     -> go build, go vet, golangci-lint, go test
#   web/                            -> npm run lint, CI=1 npm run test
# Exit 0: tudo verde ou nada relevante. Exit 1: alguma checagem falhou (as
# últimas 60 linhas de cada falha vão para o stderr).
# Ferramenta ausente (golangci-lint, sqlc, web/node_modules) pula a checagem.
# Nunca lê .env. Compatível com bash 3.2 e utilitários BSD (macOS).
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1

# Ferramentas Go (golangci-lint, sqlc) costumam ficar fora do PATH do hook.
if command -v go >/dev/null; then PATH="$PATH:$(go env GOPATH)/bin"; fi

base="${VERIFY_BASE_REF:-origin/develop}"
changed=""
if git rev-parse --verify --quiet "$base^{commit}" >/dev/null; then
  changed=$(git diff --name-only "$base"...HEAD 2>/dev/null)
else
  echo "verify: base '$base' não encontrada; considerando só mudanças locais" >&2
  base=""
fi
changed=$(printf '%s\n%s\n%s\n' "$changed" \
  "$(git diff --name-only HEAD 2>/dev/null)" \
  "$(git ls-files --others --exclude-standard)" | grep -v '^$' | sort -u)

relevant=$(grep -E '^api/db/(queries|migrations)/|^api/sqlc\.yaml$|^api/.*\.go$|^web/' <<<"$changed")
if [ -z "$relevant" ]; then
  echo "verify: nenhuma mudança relevante; nada a verificar"
  exit 0
fi

out=""
run() {
  local o
  echo "verify: \$ $*"
  if ! o=$("$@" 2>&1); then
    out+="\$ ${*}"$'\n'"$(printf '%s' "$o" | tail -n 60)"$'\n\n'
  fi
}

if grep -q '^api/db/queries/' <<<"$relevant"; then run scripts/check-tenancy.sh; fi
if grep -q '^api/db/migrations/' <<<"$relevant"; then run env BASE_REF="$base" scripts/check-migrations.sh; fi
if grep -qE '^api/db/(queries|migrations)/|^api/sqlc\.yaml$' <<<"$relevant"; then run scripts/check-sqlc-drift.sh; fi

if [ -f api/go.mod ] && grep -q '^api/.*\.go$' <<<"$relevant"; then
  pkgs=$(grep '^api/.*\.go$' <<<"$relevant" | sed 's#^api/#./#' | xargs -n1 dirname | sort -u |
    while read -r d; do [ -d "api/$d" ] && echo "$d"; done | tr '\n' ' ')
  [ -n "$pkgs" ] || pkgs="./..."
  run bash -c "cd api && go build ./... && go vet $pkgs"
  if command -v golangci-lint >/dev/null; then
    run bash -c "cd api && golangci-lint run $pkgs"
  else
    echo "verify: golangci-lint não instalado; lint do Go ignorado" >&2
  fi
  run bash -c "cd api && go test $pkgs"
fi

if [ -f web/package.json ] && grep -q '^web/' <<<"$relevant"; then
  if [ -d web/node_modules ]; then
    run bash -c "cd web && npm run --silent lint"
    run bash -c "cd web && CI=1 npm run --silent test"
  else
    echo "verify: web/node_modules ausente; lint e testes do web ignorados (rode npm ci)" >&2
  fi
fi

if [ -n "$out" ]; then
  printf 'Verificações falhando na parte alterada (AGENTS.md §13). Corrija antes de encerrar:\n\n%s' "$out" >&2
  exit 1
fi
echo "verify: tudo verde"
exit 0
