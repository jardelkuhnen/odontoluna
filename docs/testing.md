# Testes

Detalhe da antiga §11 do [`AGENTS.md`](../AGENTS.md).

| O quê | Como | Obrigatório |
|-------|------|-------------|
| Unidade | Teste de tabela, sem banco, rede nem relógio real | Toda função com lógica nova ou alterada (ver abaixo) |
| Mutação | `gremlins` (Go) e Stryker (frontend) sobre o código alterado, só local | Todo PR que muda lógica (ver abaixo) |
| Service | Integração com Postgres real (`testutil.NewDB(t)`) | Todo caso de uso e regra de estado |
| Handler | `httptest` + banco real: status, envelope, papel, validação | Todo endpoint |
| Isolamento | `testutil.TwoClinics(t)` | Todo endpoint (multi-tenancy, AGENTS.md) |
| Utilitários BR | Teste de tabela | CPF, CNPJ, dinheiro, datas |
| Frontend utils/composables | Vitest | Formatação e regras |
| Fluxos principais | Playwright com seed de demo | Um fluxo por entrega |
| Regressão E2E | Agente `qa-e2e` com `docs/qa/features` (Gherkin, [ADR 0004](adr/0004-qa-gherkin-por-agente.md)) | Antes de release e em PR que muda fluxo de tela |

Testes não dependem de ordem nem de dados de outro teste.

## Testes de unidade (sempre)

- Todo código novo ou alterado com lógica (condição, cálculo, conversão,
  validação, transição de estado) ganha teste de unidade no mesmo commit.
- Alvo: `model.go` (enums, transições, erros), cálculos e validações do
  service extraídos em funções puras, `platform/*` (`br`, `httpx`, `auth`),
  `web/app/utils` e composables.
- Sem mocks de repository: a regra "sem interfaces de uma implementação só"
  ([architecture/backend.md](architecture/backend.md)) continua valendo.
  Lógica que precisa de teste de unidade é extraída para função pura; o que
  depende do banco fica no teste de integração.
- Go: arquivo `<arquivo>_test.go` ao lado do código, `t.Parallel()`, casos
  em tabela cobrindo caminho feliz, bordas e erro. Relógio via parâmetro
  (`now time.Time`), nunca `time.Now()` dentro da regra.
- Testes de integração (Postgres real) levam `//go:build integration`, para
  que a suíte de unidade rode em segundos e sirva de base ao teste de
  mutação.
- Todo pacote que usa `testutil.NewDB` declara em `main_integration_test.go`
  (`//go:build integration`):
  `func TestMain(m *testing.M) { os.Exit(testutil.Main(m)) }`.
- Em vitest "unit", composables e utils não têm auto-import.
- Bug corrigido começa com um teste que falha.

## Testes de mutação (sempre, só local)

- Todo PR que muda lógica roda teste de mutação **no código alterado** em
  relação à branch-base do PR (`develop`; `main` em hotfix),
  **localmente**. O pipeline nunca roda teste de mutação
  ([ADR 0014](adr/0014-mutacao-so-local.md)). Ferramentas e motivo em
  [ADR 0002](adr/0002-testes-de-mutacao.md).
- Go: `gremlins unleash --diff <branch-base> --threshold-efficacy 80`, sobre
  a suíte de unidade (sem a tag `integration`). Em worktree sem `develop`
  local, use `make -C api mutation MUTATION_BASE=origin/develop`.
- Frontend: Stryker com `@stryker-mutator/vitest-runner`, modo
  `--incremental`, `thresholds.break: 80` (`npm run test:mutation`).
- Critério: **eficácia ≥ 80%** (mutantes mortos ÷ mutantes cobertos) no
  código alterado. Mutante sobrevivente vira teste novo, não exceção.
- Mutante equivalente (não muda comportamento) pode ser ignorado com
  comentário explicando o motivo no PR.
- Nada no pipeline confere isso: o autor registra o resultado (eficácia por
  ferramenta) na descrição do PR, para o revisor ver.

## Testcontainers no Colima (macOS)

Ver [dev-environment.md](dev-environment.md#testcontainers-no-colima-macos).
