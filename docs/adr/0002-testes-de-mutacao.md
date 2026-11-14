# ADR 0002 — Testes de unidade e de mutação obrigatórios

- **Status:** aceito
- **Data:** 2026-09-24

> **Substituído em parte pelo [0012](0012-mutacao-no-pr-e-no-release.md):**
> o item 4 da decisão (a CI roda os dois no PR) mudou. No PR a mutação Go
> roda só quando há arquivo Go alterado; há também um workflow de release
> sobre o acumulado; o Stryker não roda no CI. O resto deste ADR vale.

## Contexto

Boa parte do código é escrita por agentes (AGENTS.md §14). Cobertura de
linhas não garante que os testes verificam algo: um teste sem asserção
cobre tudo e não pega nada. Regras de negócio do produto (valores em
centavos, estados de consulta e orçamento, CPF/CNPJ, isolamento) precisam
de testes que falhem quando o código muda de comportamento.

O teste de mutação mede isso: altera o código (troca `<` por `<=`, `+` por
`-`, remove condições) e verifica se algum teste falha.

## Decisão

1. **Teste de unidade obrigatório** para toda lógica nova ou alterada
   (AGENTS.md §11). Sem mocks de repository: lógica testável em unidade é
   extraída para função pura, mantendo a §5.
2. **Testes de integração com a tag `integration`** (`//go:build
   integration`), para a suíte de unidade rodar sem Docker e em segundos.
3. **Teste de mutação no código alterado**, com eficácia mínima de 80%:
   - Go: [`gremlins`](https://gremlins.dev), com `--diff main` e
     `--threshold-efficacy 80`. Instalado como ferramenta
     (`go install`), não entra no `go.mod`.
   - Frontend: [Stryker](https://stryker-mutator.io) com
     `@stryker-mutator/core` e `@stryker-mutator/vitest-runner` como
     `devDependencies`, modo `--incremental`, `thresholds.break: 80`.
4. A CI roda ambos no PR e bloqueia o merge abaixo do limite.

## Alternativas

- **`go-mutesting`:** menos mantido e sem modo por diff.
- **Mutação sobre testes de integração:** cada mutante subiria o
  Postgres; inviável em tempo. Services ficam cobertos pela integração e a
  lógica pura pela mutação.
- **Só meta de cobertura de linhas:** não mede a qualidade das asserções.

## Consequências

- Mais testes por tarefa e PRs um pouco mais lentos na CI.
- Mutantes em código só coberto por integração aparecem como "não
  cobertos" e não contam na eficácia; o incentivo é extrair a regra para
  função pura com teste de unidade.
- Mutantes equivalentes são ignorados com justificativa no PR.
- Os alvos `make -C api test-unit`, `make -C api mutation` e
  `npm run test:mutation` e o passo da CI entram na tarefa de setup do
  projeto.
