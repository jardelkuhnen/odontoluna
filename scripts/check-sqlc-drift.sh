#!/usr/bin/env bash
# Garante que api/internal/db está em dia com db/queries e migrações
# (AGENTS.md §9: depois de alterar queries ou migrações, rodar make sqlc).
set -euo pipefail

cd "$(dirname "$0")/.."

[ -f api/sqlc.yaml ] || exit 0
if ! command -v sqlc >/dev/null; then
  echo "sqlc não instalado; verificação de drift ignorada" >&2
  exit 0
fi

snapshot() { find api/internal/db -type f -exec shasum {} + 2>/dev/null | sort || true; }

before=$(snapshot)
make -C api sqlc >/dev/null
after=$(snapshot)
if [ "$before" != "$after" ]; then
  echo "api/internal/db estava desatualizado; \"make sqlc\" regenerou os arquivos abaixo. Inclua-os na mudança:" >&2
  diff <(echo "$before") <(echo "$after") | grep '^>' | awk '{print $3}' >&2 || true
  exit 1
fi
