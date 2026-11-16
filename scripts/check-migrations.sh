#!/usr/bin/env bash
# Verifica as migrações goose (AGENTS.md §6 e §9).
#
#   - todo arquivo tem "-- +goose Down" com pelo menos um comando;
#   - toda "create table" de negócio tem coluna clinic_id e um índice
#     (ou unique/primary key) começando por clinic_id no mesmo arquivo;
#   - com BASE_REF definido (CI), migrações existentes em BASE_REF não
#     podem ser alteradas, renomeadas nem apagadas, e toda migração nova
#     tem versão maior que a maior de BASE_REF (o goose recusa migração
#     fora de ordem).
# Tabela sem clinic_id por decisão: comentário na linha anterior à
#   create table:  -- tenancy: exempt <motivo>
#
# Uso: [BASE_REF=origin/develop] scripts/check-migrations.sh [arquivo.sql ...]
set -euo pipefail

cd "$(dirname "$0")/.."

EXEMPT_TABLES="clinics"
errors=0

if [ -n "${BASE_REF:-}" ]; then
  changed=$(git diff --name-only --diff-filter=MDR "$BASE_REF"...HEAD -- api/db/migrations || true)
  if [ -n "$changed" ]; then
    echo "migrações já mescladas não podem ser editadas (AGENTS.md §9); crie uma nova:" >&2
    echo "$changed" >&2
    errors=1
  fi

  # Versão = número antes do primeiro "_"; compara como inteiro, como o goose.
  version() { local v="${1##*/}"; v="${v%%_*}"; echo "$((10#$v))"; }
  max=0
  while IFS= read -r f; do
    case "$f" in *.sql) v=$(version "$f"); [ "$v" -gt "$max" ] && max=$v ;; esac
  done < <(git ls-tree --name-only "$BASE_REF" api/db/migrations/)
  while IFS= read -r f; do
    case "$f" in *.sql) ;; *) continue ;; esac
    if [ "$(version "$f")" -le "$max" ]; then
      echo "$f: versão não é maior que a maior de $BASE_REF ($max); recrie com \"make -C api migration name=<nome>\" (AGENTS.md §9)" >&2
      errors=1
    fi
  done < <(git diff --name-only --diff-filter=A "$BASE_REF"...HEAD -- api/db/migrations)
fi

if [ "$#" -gt 0 ]; then
  files=("$@")
else
  shopt -s nullglob
  files=(api/db/migrations/*.sql)
fi

for f in ${files[@]+"${files[@]}"}; do
  [ -f "$f" ] || continue
  awk -v exempt="$EXEMPT_TABLES" '
    { lines[NR] = $0; text = text tolower($0) "\n" }
    /^--[ \t]*\+goose[ \t]+Down/ { down = NR }
    END {
      if (!down) {
        printf "%s: sem \"-- +goose Down\"\n", FILENAME; bad = 1
      } else {
        has = 0
        for (i = down + 1; i <= NR; i++) if (lines[i] !~ /^[ \t]*(--.*)?$/) has = 1
        if (!has) { printf "%s: \"-- +goose Down\" vazio\n", FILENAME; bad = 1 }
      }

      for (i = 1; i <= NR; i++) {
        l = tolower(lines[i])
        if (l !~ /create[ \t]+table/) continue
        if (i > 1 && lines[i - 1] ~ /--[ \t]*tenancy:[ \t]*exempt[ \t]+[^ \t]/) continue
        t = l
        sub(/.*create[ \t]+table[ \t]+(if[ \t]+not[ \t]+exists[ \t]+)?/, "", t)
        sub(/[ \t(].*/, "", t); sub(/^public\./, "", t)
        if ((" " exempt " ") ~ (" " t " ")) continue

        body = ""
        for (j = i; j <= NR; j++) { body = body tolower(lines[j]) "\n"; if (lines[j] ~ /\);[ \t]*$/) break }
        if (body !~ /clinic_id[ \t]+uuid[ \t]+not[ \t]+null[ \t]+references[ \t]+clinics/) {
          printf "%s:%d: tabela %s sem \"clinic_id uuid not null references clinics(id)\"\n", FILENAME, i, t; bad = 1
        }
        idx = "on[ \t]+(public\\.)?" t "[ \t]*(using[ \t]+[a-z]+[ \t]*)?\\([ \t]*clinic_id"
        key = "(unique|primary[ \t]+key)[ \t]*\\([ \t]*clinic_id"
        if (text !~ idx && body !~ key) {
          printf "%s:%d: tabela %s sem índice começando por clinic_id\n", FILENAME, i, t; bad = 1
        }
      }
      exit bad
    }
  ' "$f" || errors=1
done

exit "$errors"
