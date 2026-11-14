# ADR 0004 — Regressão ponta a ponta em Gherkin executada por agente

- **Status:** aceito
- **Data:** 2026-10-18

## Contexto

Os testes de navegador (`web/tests/e2e/`) cobrem só a vitrine do design
system, o login e o cadastro, quase sempre com a API simulada. Pacientes,
agenda, configurações, papéis e o isolamento entre clínicas não têm
regressão ponta a ponta: um PR pode quebrar um fluxo sem ninguém ver.

A T-39 (E2E automatizado no CI) depende de orçamentos e pagamentos, que
ainda não têm tela. Esperar por ela deixa o MVP sem regressão até o fim.

## Decisão

1. Os fluxos esperados ficam em **Gherkin pt-BR** (`# language: pt`), um
   `.feature` por área, em `docs/qa/features/`. O formato é legível por
   quem não programa e descreve comportamento, não implementação.
2. Quem executa é o agente **`qa-e2e`** (`.claude/agents/qa-e2e.md`), no
   navegador, com a skill `playwright-skill`, contra a API e o seed reais.
   O agente gera um relatório pass/fail em `/tmp` e classifica cada falha
   como bug do app ou cenário desatualizado. Ele não altera o repositório.
3. Nenhuma dependência nova: não há step definitions nem runner de Gherkin.
4. Tela nova ou comportamento alterado atualiza o `.feature` da área na
   mesma tarefa.

## Consequências

- Regressão disponível já, sem esperar a T-39.
- A execução por agente não é determinística nem bloqueia o merge: serve
  antes de release e em PR que muda fluxo de tela, não como gate de CI.
- Custo e tempo de uma rodada completa são maiores que os de uma suíte
  automatizada; `@smoke` dá a rodada curta.
- Caminho para a T-39: os mesmos `.feature` podem ser ligados a step
  definitions (ex.: `playwright-bdd`) e rodar no CI. Essa dependência nova
  pede ADR própria quando for adotada.
