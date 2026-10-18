#!/usr/bin/env bash
# Archive de worktree (hook `scripts.archive` do orca.yaml): derruba o
# ambiente do compose da worktree e remove containers, volumes e redes
# sobrando do projeto. Sempre sai 0: um archive que falha bloqueia a remoção
# da worktree.
set -uo pipefail

# shellcheck source=scripts/wt-common.sh
source "$(dirname "${BASH_SOURCE[0]}")/wt-common.sh"

root=$(wt_root)
cd "$root" || exit 0

if ! docker info >/dev/null 2>&1; then
  echo "wt-teardown: Docker não responde, nada a remover" >&2
  exit 0
fi

project=$(sed -n 's/^COMPOSE_PROJECT_NAME=//p' .env 2>/dev/null | tail -n 1)
project=${project:-$(wt_project_name "$root")}
case "$project" in
  odl-?*) ;;
  *) echo "wt-teardown: projeto '$project' fora do prefixo odl-, ignorado" >&2; exit 0 ;;
esac

docker compose -p "$project" down -v --remove-orphans ||
  echo "wt-teardown: compose down falhou, removendo sobras" >&2

# Sobras: tudo que o compose marcou com este projeto (correspondência exata,
# para não alcançar odl-foo-2 ao remover odl-foo).
filter="label=com.docker.compose.project=$project"
docker ps -aq --filter "$filter" | xargs docker rm -f -v >/dev/null 2>&1
docker volume ls -q --filter "$filter" | xargs docker volume rm -f >/dev/null 2>&1
docker network ls -q --filter "$filter" | xargs docker network rm >/dev/null 2>&1

echo "wt-teardown: projeto $project removido"
exit 0
