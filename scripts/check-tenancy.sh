#!/usr/bin/env bash
# Verifica a regra de multi-tenancy (AGENTS.md §6) nas queries sqlc.
#
# Toda query sobre tabela de negócio precisa filtrar por clinic_id:
#   - SELECT/UPDATE/DELETE: "clinic_id = @clinic_id" (ou sqlc.arg / $N);
#   - INSERT: a coluna clinic_id precisa estar presente.
# Queries que tocam só tabelas isentas (EXEMPT_TABLES) são ignoradas.
# Exceção pontual (ex.: login por e-mail): comentário dentro do bloco da query
#   -- tenancy: exempt <motivo>
#
# Uso: scripts/check-tenancy.sh [arquivo.sql ...]   (padrão: api/db/queries/*.sql)
set -euo pipefail

cd "$(dirname "$0")/.."

EXEMPT_TABLES="clinics"

if [ "$#" -gt 0 ]; then
  files=("$@")
else
  shopt -s nullglob
  files=(api/db/queries/*.sql)
fi
[ "${#files[@]}" -eq 0 ] && exit 0

awk -v exempt="$EXEMPT_TABLES" '
function check(   text, lower, n, i, tok, tables, business, t) {
  if (name == "") return
  if (block ~ /--[ \t]*tenancy:[ \t]*exempt[ \t]+[^ \t\n]/) return

  # remove comentários e normaliza
  text = block
  gsub(/--[^\n]*/, "", text)
  lower = tolower(text)
  gsub(/[\n\t,;()]/, " ", lower)

  n = split(lower, tok, / +/)
  business = ""
  for (i = 1; i < n; i++) {
    if (tok[i] == "from" || tok[i] == "join" || tok[i] == "update" || tok[i] == "into") {
      t = tok[i + 1]
      sub(/^public\./, "", t)
      if (t == "" || t ~ /^(select|lateral|unnest|generate_series)$/ || t ~ /^[@$]/) continue
      if ((" " exempt " ") ~ (" " t " ")) continue
      business = business " " t
    }
  }
  if (business == "") return

  lower = tolower(text)
  if (lower ~ /^[ \t\n]*(with[^;]*)?insert[ \t\n]+into/) {
    if (lower !~ /clinic_id/) fail("INSERT sem coluna clinic_id")
  } else if (lower !~ /clinic_id[ \t\n]*=[ \t\n]*(@clinic_id|sqlc\.arg\([ \t]*clinic_id[ \t]*\)|\$[0-9]+)/) {
    fail("sem filtro \"clinic_id = @clinic_id\" (tabelas:" business ")")
  }
}
function fail(msg) {
  printf "%s:%d: query %s %s\n", FILENAME_OF_BLOCK, line, name, msg
  errors++
}
FNR == 1 { check(); name = ""; block = "" }
/^--[ \t]*name:/ {
  check()
  name = $3; line = FNR; block = ""; FILENAME_OF_BLOCK = FILENAME
  next
}
{ block = block $0 "\n" }
END {
  check()
  if (errors > 0) {
    print "\nmulti-tenancy (AGENTS.md §6): filtre por clinic_id ou marque \"-- tenancy: exempt <motivo>\"." > "/dev/stderr"
    exit 1
  }
}
' "${files[@]}"
