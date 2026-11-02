#!/usr/bin/env bash
# Compara dois resultados de benchmark Go com benchstat (docs/benchmarks.md).
#
# Escreve a tabela em Markdown na saída padrão (a CI anexa ao resumo do job) e
# emite ::warning:: para cada benchmark cujo tempo por operação (sec/op)
# piorou mais que BENCH_WARN_PCT (padrão 20) com significância estatística
# (p < 0,05; benchstat mostra "~" quando não há). Nunca falha por regressão:
# o runner compartilhado é ruidoso, então regressão é aviso, não bloqueio.
#
# Uso: scripts/bench-compare.sh base.txt pr.txt
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "uso: $0 base.txt pr.txt" >&2
  exit 2
fi
old=$1
new=$2
threshold=${BENCH_WARN_PCT:-20}

out=$(benchstat "$old" "$new")

echo '```'
echo "$out"
echo '```'

# Só a tabela de sec/op: o cabeçalho de cada tabela traz a unidade.
echo "$out" | awk -v limit="$threshold" '
  /sec\/op/ { in_time = 1; next }
  /B\/op|allocs\/op/ { in_time = 0 }
  in_time && match($0, /\+[0-9.]+% \(p=[0-9.]+/) {
    split(substr($0, RSTART, RLENGTH), parts, /[% =(]+/)
    delta = parts[1] + 0
    p = parts[3] + 0
    if (delta > limit && p < 0.05) {
      printf "::warning title=Regressão de performance::%s: tempo por operação %s%% acima da base (limite %s%%, p=%s)\n", $1, delta, limit, p
    }
  }'
