#!/usr/bin/env bash
# Funções compartilhadas por wt-setup.sh e wt-teardown.sh (usar com `source`).

# Raiz da worktree: ORCA_WORKTREE_PATH (hooks do Orca) ou o repositório do script.
wt_root() {
  if [ -n "${ORCA_WORKTREE_PATH:-}" ]; then
    printf '%s\n' "$ORCA_WORKTREE_PATH"
  else
    (cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
  fi
}

# Nome do projeto do compose: odl-<slug>, slug em [a-z0-9-] com até 40 caracteres.
wt_project_name() {
  local name slug
  name="${ORCA_WORKSPACE_NAME:-$(basename "$1")}"
  slug=$(printf '%s' "$name" | tr '[:upper:]' '[:lower:]' | tr -c 'a-z0-9\n' '-' |
    sed -e 's/--*/-/g' -e 's/^-//' -e 's/-$//' | cut -c1-40 | sed -e 's/-$//')
  printf 'odl-%s\n' "${slug:-worktree}"
}
