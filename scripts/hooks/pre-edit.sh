#!/usr/bin/env bash
# Hook PreToolUse (Edit|Write|MultiEdit): bloqueia edições proibidas pelo AGENTS.md.
# Exit 2 cancela a ferramenta e devolve o stderr ao agente.
set -uo pipefail

command -v jq >/dev/null || exit 0
root="$(cd "$(dirname "$0")/../.." && pwd)"
file=$(jq -r '.tool_input.file_path // empty')
[ -n "$file" ] || exit 0
rel="${file#"$root"/}"

block() { echo "bloqueado: $1" >&2; exit 2; }

case "$rel" in
  api/internal/db/*)
    block "api/internal/db é gerado pelo sqlc (AGENTS.md §9). Altere api/db/queries ou migrações e rode \"make -C api sqlc\"." ;;
  .env|.env.*|*/.env|*/.env.*)
    case "$rel" in *.example) ;; *) block "arquivos .env não são editados por agentes; use .env.example." ;; esac ;;
  api/db/migrations/*)
    # migração que já está na develop não é editada (AGENTS.md §9)
    if git -C "$root" rev-parse --verify -q origin/develop >/dev/null &&
       git -C "$root" cat-file -e "origin/develop:$rel" 2>/dev/null; then
      block "$rel já está na develop; migração mesclada não é editada (AGENTS.md §9). Crie uma nova migração."
    fi ;;
esac

exit 0
