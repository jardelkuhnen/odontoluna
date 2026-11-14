# ADR 0002 — Testes de unidade e de mutação obrigatórios

- **Status:** aceito
- **Data:** 2026-09-24

> **Substituído em parte pelo [0012](0012-mutacao-so-em-release.md):**
> o item 4 da decisão (a CI roda os dois no PR) mudou. A mutação Go roda no
> CI só em branch `release/*`, sobre o acumulado desde a tag anterior; o
> PR não a roda; o Stryker não roda no CI. O resto deste ADR vale.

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

## Adendo (JBK-127): Stryker nos utilitários da vista 3D

Escopo: `web/app/utils/odontogram3d/` (math, mesh, teeth, layout, faces, sdf,
bone, camera, scene). `gl/` fica de fora por decisão da ADR 0011 D3
(GPU e DOM, coberto por E2E).

### Como rodar

`npm run test:mutation` já cobre esses arquivos (`app/utils/**/*.ts`), mas
roda também a suíte `nuxt` a cada mutante e leva horas. Para só a vista 3D,
use a suíte de unidade:

```bash
cd web
TZ=UTC npx stryker run \
  --mutate 'app/utils/odontogram3d/*.ts' \
  --ignorePatterns 'tests/nuxt,tests/unit/composables,tests/unit/utils/*.test.ts' \
  --coverageAnalysis perTest
```

Custo: são ~2770 mutantes, 62% deles estáticos (tabelas de constantes dos
dentes e da arcada, executadas no carregamento do módulo). Cada mutante
estático roda a suíte inteira do 3D (~12 s com o Stryker), então a rodada
completa leva de 30 a 60 min numa máquina livre. Para iterar sobre código
não estático, acrescente `--ignoreStatic`; o gate vale sem ele.

Os testes de malha (`bone.test.ts`, `teeth.test.ts`) fixam
`vi.setConfig({ testTimeout: 30_000 })`: com o código instrumentado e a CPU
disputada passavam de 5 s e a rodada inicial do Stryker falhava.

### Estado da medição

A eficácia de 80% **ainda não foi medida**: a rodada completa não foi
concluída nesta entrega. O que foi feito no lugar:

- cobertura de linhas 100% e de ramos 99,7% nos nove arquivos (v8, só como
  indício: não substitui o teste de mutação);
- testes novos para os ramos de guarda que ficavam sem exercício (divisão
  por zero em `curveAt`, `M4.normal3` singular e o gradiente nulo do
  `surfaceNets`; `canalScale` e raiz achatada em `buildRootTube`).

A primeira rodada completa com a linha de comando acima deve abrir os
mutantes sobreviventes; cada um vira teste novo, e os equivalentes ficam com
comentário no PR.

### CI

O `ci.yml` não tem job do frontend (nem lint, nem Vitest), só o `gremlins`
do Go. Decisão: **o gate do Stryker segue manual** por enquanto; esta
entrega não altera o CI. Proposta para uma tarefa própria:

1. criar o job `web` (`npm ci`, `npm run lint`, `npm run test`);
2. rodar o Stryker só em PR que altere `web/app/utils/**` ou
   `web/app/composables/**`, com `--incremental` e o arquivo de incremental
   em cache (`actions/cache`) para que cada PR remute só o que mudou;
3. ignorar mutantes estáticos no PR (`--ignoreStatic`) e rodar a mutação
   completa, com os estáticos, na `main` à noite;
4. manter `thresholds.break: 80`.
