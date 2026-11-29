#!/usr/bin/env bash
# Checagens de domínio do OdontoLuna, chamadas pelo hook Stop do plugin
# dev-harness (stop-gate, 1.3.0+). Também roda à mão na raiz: scripts/verify.sh
#
# O plugin já roda antes, sozinho, os verificadores padrão da stack:
#   verifiers/go.sh (api/go.mod) -> go build, go vet, golangci-lint, go test
#   verifiers/ts.sh (web/)       -> lint, typecheck, CI=1 test
# Aqui ficam só as invariantes que o compilador não vê (AGENTS.md §6 e §9),
# sobre o diff da branch inteira contra a base ($VERIFY_BASE_REF, padrão
# origin/develop) mais as mudanças locais (staged, unstaged e untracked):
#   api/db/queries                  -> check-tenancy.sh
#   api/db/migrations               -> check-migrations.sh (com BASE_REF)
#   queries, migrations, sqlc.yaml  -> check-sqlc-drift.sh
# Exit 0: tudo verde ou nada relevante. Exit 1: alguma checagem falhou (as
# últimas 60 linhas de cada falha vão para o stderr).
# sqlc ausente pula o drift (o próprio script decide). Nunca lê .env.
# Compatível com bash 3.2 e utilitários BSD (macOS).
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1

# sqlc costuma ficar em $(go env GOPATH)/bin, fora do PATH do hook.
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

relevant=$(grep -E '^api/db/(queries|migrations)/|^api/sqlc\.yaml$' <<<"$changed")
if [ -z "$relevant" ]; then
  echo "verify: nenhuma mudança de domínio; nada a verificar"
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
run scripts/check-sqlc-drift.sh

if [ -n "$out" ]; then
  printf 'Checagens de domínio falhando na parte alterada (AGENTS.md §6 e §9). Corrija antes de encerrar:\n\n%s' "$out" >&2
  exit 1
fi
echo "verify: tudo verde"
exit 0
