# Benchmarks de performance da API

Benchmarks Go (`func BenchmarkXxx`) dos caminhos mais usados, contra Postgres
real. Código em `api/internal/bench/`. Na CI o job `bench` roda só quando uma
GitHub Release é publicada e em `workflow_dispatch`, nunca em PR nem em push
na `develop`. Em mudança que toca `api/`, o agente roda o bench localmente e
compara com a base.

## Como rodar

Precisa de Docker (testcontainers, como os testes de integração; no Colima,
ver as variáveis em AGENTS.md §12).

```bash
make bench                                 # da raiz; equivale a make -C api bench
make -C api bench                          # todos, ~1 min
make -C api bench BENCH=AgendaDay          # um (regex do -bench)
make -C api bench BENCH_TIME=1s BENCH_COUNT=10   # mais preciso, mais lento
```

Padrão: `BENCH_TIME=300ms` por rodada e `BENCH_COUNT=6` repetições. O
benchstat precisa de pelo menos 5 repetições para dizer se uma diferença é
real; mais tempo ou repetições só quando o ruído atrapalhar.

Para comparar duas versões na sua máquina (obrigatório no PR quando a
mudança toca `api/`):

```bash
go install golang.org/x/perf/cmd/benchstat@latest
git checkout develop && make -C api bench > /tmp/base.txt
git checkout minha-branch && make -C api bench > /tmp/novo.txt
scripts/bench-compare.sh /tmp/base.txt /tmp/novo.txt
```

`scripts/bench-compare.sh` imprime a tabela do `benchstat` e emite aviso se
algum `sec/op` piorar mais de 20% com p < 0,05. Cole a tabela na evidência
do PR. O comando nunca falha por regressão.

(Se a branch-base ainda não tem `internal/bench`, copie a pasta e
`internal/platform/testutil` da sua branch para a base antes de rodar.)

## O que é medido

Cada benchmark passa pelo router real (`server.New`) via `httptest`:
middlewares, autenticação, handler, service, repository e Postgres.
`b.ReportAllocs()` está ligado em todos.

| Benchmark | Rota | O que exercita |
|-----------|------|----------------|
| `AgendaDay` | `GET /appointments?from&to` (1 dia) | 160 consultas, view `appointment_details` |
| `AgendaWeek` | `GET /appointments?from&to` (7 dias) | 1.120 consultas |
| `PatientsList` | `GET /patients?page&page_size` | paginação em 5 mil pacientes |
| `PatientsSearch` | `GET /patients?q=` | busca por nome (trigrama + `unaccent`) |
| `ReportReceived` | `GET /reports/received` | agregação de pagamentos e estornos por dia e forma |
| `QuoteCreate` | `POST /quotes` | orçamento de 3 itens, numeração por clínica |
| `Payment` | `POST /payments` | trava o orçamento, soma o livro, grava |
| `AppointmentComplete` | `POST /appointments/{id}/status` | conclui: baixa de estoque da ficha técnica e cobrança dos procedimentos, numa transação |

## Dataset

Criado **uma vez por execução** (`dataset_integration_test.go`,
`sql_integration_test.go`), direto em SQL com `generate_series`, sem
aleatoriedade nos dados: o mesmo volume e a mesma distribuição em toda
execução. Datas são fixas (`benchDay = 2026-10-13`), nunca relativas a hoje.

| | Clínica A (medida) | Clínica B (isolamento) |
|---|---|---|
| Pacientes | 5.000 | 500 |
| Consultas | 50.000 (8 dentistas e salas, 20 horários por dia) | 5.000 |
| Orçamentos aceitos | 6.000 (2 itens cada) | 600 |
| Pagamentos | ~6,7 mil, com estornos | proporcional |
| Catálogo | 20 procedimentos, 10 materiais, ficha técnica | idem |

A clínica B só existe para provar o filtro por `clinic_id` em volume: ao
semear, o dataset confere pela API que a A lista exatamente 5.000 pacientes,
a B 500, e que um paciente da B pedido com token da A dá 404. Se o dataset
mudar de forma que os benchmarks deixem de medir o que dizem (ex.: a agenda
do dia não ter mais 160 consultas), eles falham em vez de medir outra coisa.

`AppointmentComplete` e `QuoteCreate` gravam: criam as consultas a concluir
(em 2031, fora do dataset) antes de cada rodada, fora da medição.

## Na CI e no PR

Job `bench` (`.github/workflows/ci.yml`):

- **Não roda** em `pull_request` nem em push na `develop`.
- **GitHub Release** (`release: published`, tags `v*`) e **`workflow_dispatch`:**
  roda os benchmarks e publica os números no resumo do job, com o `.txt`
  bruto no artefato `bench`. Não compara com uma base. Não escuta push de
  tag, para não rodar duas vezes quando a tag e a release nascem juntas.
- **PR que toca `api/`:** o agente roda `make -C api bench` (ou `make bench`
  na raiz) localmente nas duas pontas, compara com `scripts/bench-compare.sh`
  e coloca o resultado na evidência do PR. Regressão é aviso, não bloqueio.

## Como ler

```
              │  base.txt   │             novo.txt                │
              │   sec/op    │   sec/op     vs base                │
AgendaDay-12    16.0m ± 2%    20.1m ± 3%   +25.6% (p=0.002 n=6)
PatientsList-12 24.7m ± 1%    24.5m ± 2%        ~ (p=0.310 n=6)
```

- `sec/op` é o tempo por requisição; `B/op` e `allocs/op`, memória por
  requisição. Menos é melhor.
- `± 2%` é a variação entre as repetições. Muito alta (>10%) quer dizer
  ruído: rode de novo antes de concluir algo.
- `~` é diferença sem significância estatística: trate como igual.
- `+25.6% (p=0.002 n=6)` é piora real (p < 0,05 em 6 amostras).

**Regressão não falha a CI.** O runner compartilhado é ruidoso; um `sec/op`
mais de **20% pior com p < 0,05** vira um aviso (`::warning::`) no job,
emitido por `scripts/bench-compare.sh` (limite em `BENCH_WARN_PCT`). Aviso
numa mudança que não toca o caminho medido é provavelmente ruído: rode o job
de novo. Numa que toca, investigue antes do merge.

## Acrescentar um benchmark

Em `bench_integration_test.go`: carregue o dataset com `load(b)`, valide o
resultado da primeira chamada fora da medição (`d.rows`) e meça com
`b.ReportAllocs()` + `b.ResetTimer()`. Prefira rodízio entre várias
entradas a repetir a mesma, para não medir só cache do Postgres.

