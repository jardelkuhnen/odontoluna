#!/usr/bin/env bash
# Setup de worktree (hook `scripts.setup` do orca.yaml): gera o .env com
# projeto do compose e portas próprios, para que várias worktrees subam o
# ambiente ao mesmo tempo. Não sobrescreve um .env existente.
#
# WT_SETUP_BOOT=1 também sobe db + mailpit e roda migrate + seed.
set -euo pipefail

# shellcheck source=scripts/wt-common.sh
source "$(dirname "${BASH_SOURCE[0]}")/wt-common.sh"

root=$(wt_root)
cd "$root"

if [ -f .env ]; then
  echo "wt-setup: .env já existe, mantido"
  exit 0
fi

project=$(wt_project_name "$root")

# Faixas por serviço: base + deslocamento (0-99) derivado do nome da worktree.
port_used() { nc -z 127.0.0.1 "$1" >/dev/null 2>&1; }

# Deslocamentos já reservados por .env de outras worktrees, ainda que o
# ambiente delas esteja parado.
reserved_offsets() {
  local wt p
  git worktree list --porcelain | sed -n 's/^worktree //p' | while read -r wt; do
    p=$(sed -n 's/^DB_PORT=//p' "$wt/.env" 2>/dev/null || true)
    if [[ "$p" =~ ^[0-9]+$ ]]; then echo $((p - 15400)); fi
  done
}
reserved=" $(reserved_offsets | tr '\n' ' ') "

start=$(( $(printf '%s' "$project" | cksum | cut -d' ' -f1) % 100 ))
offset=
for i in $(seq 0 99); do
  o=$(( (start + i) % 100 ))
  case "$reserved" in *" $o "*) continue ;; esac
  if ! port_used $((15400 + o)) && ! port_used $((11000 + o)) &&
     ! port_used $((18000 + o)) && ! port_used $((18200 + o)) &&
     ! port_used $((13000 + o)); then
    offset=$o
    break
  fi
done
[ -n "$offset" ] || { echo "wt-setup: nenhum conjunto de portas livre" >&2; exit 1; }

db=$((15400 + offset)); smtp=$((11000 + offset)); ui=$((18000 + offset))
api=$((18200 + offset)); web=$((13000 + offset))

if [ -f .env.example ]; then cp .env.example .env; else : > .env; fi

set_var() {
  awk -v k="$1" -v v="$2" 'BEGIN { FS = OFS = "=" }
    $1 == k { $0 = k "=" v; f = 1 }
    { print }
    END { if (!f) print k "=" v }' .env > .env.tmp && mv .env.tmp .env
}

set_var COMPOSE_PROJECT_NAME "$project"
set_var DB_PORT "$db"
set_var API_PORT "$api"
set_var WEB_PORT "$web"
set_var SMTP_PORT "$smtp"
set_var MAILPIT_UI_PORT "$ui"
set_var DATABASE_URL "postgres://odontoluna:odontoluna@localhost:$db/odontoluna?sslmode=disable"
set_var APP_URL "http://localhost:$web"
set_var NUXT_PUBLIC_API_BASE "http://localhost:$api/api/v1"

echo "wt-setup: projeto $project — web :$web, api :$api, db :$db, mailpit :$ui (SMTP :$smtp)"

if [ "${WT_SETUP_BOOT:-}" = 1 ]; then
  docker compose up -d --wait db mailpit
  make -C api migrate seed
fi
