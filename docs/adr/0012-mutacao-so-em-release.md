# ADR 0012 — Teste de mutação só em branch `release/*`

- **Status:** **substituído pelo [0014](0014-mutacao-so-local.md)**
  (2026-11-18: a mutação deixa de rodar também em `release/*`; o workflow
  `mutation-release.yml` foi removido). Era: aceito (atualizado em
  2026-11-15: fluxo de release com `develop`, veja "Atualização")
- **Data:** 2026-11-14
- **Issue:** JBK-130
- **Substitui em parte:** [0002](0002-testes-de-mutacao.md), item 4 da
  decisão ("A CI roda ambos no PR e bloqueia o merge abaixo do limite")

## Contexto

O passo "Teste de mutação no código alterado" do job `api` roda em todo
PR e leva cerca de 22 min. O resto do job (build, lint e testes de
integração) leva cerca de 4 min. No PR #98, que só mexia no `web`, o
passo registrou 22,3 min, `Killed: 888, Lived: 29, Not covered: 1264`.

A causa é o `gremlins` v0.6.0: com `--diff origin/main` e **nenhum arquivo
Go alterado**, ele não filtra nada e muta o módulo inteiro. Reproduzido
neste repositório: `cd api && gremlins unleash --config .gremlins.yaml
--diff origin/main --dry-run .` lista 917 mutantes executáveis e 1264 não
cobertos. Com **ao menos um arquivo Go** no diff o filtro funciona:
um diff de uma função nova com teste muta 2 mutantes e o `make mutation`
termina em cerca de 14 s.

O dono do projeto decidiu que a mutação não roda em todo PR: roda quando
já há vários PRs mergeados, numa branch `release/*`. Há uma tag (`v1.0.0`).
O repositório não tem proteção de branch (a API devolve 403 por falta de
plano): hoje o gate vale por convenção, e nada impede o merge com CI
vermelho.

## Decisão

1. **A mutação Go roda só em branch `release/*`.** O workflow
   `mutation-release.yml` dispara em push para `release/**` e em
   `workflow_dispatch` (entrada `base`, para testar sem criar branch).
   Ele roda `make mutation MUTATION_BASE=<base>` sobre o diff **desde a
   tag anterior** e reprova abaixo de 80% de eficácia.
   - Base: a entrada `base`, se informada; senão a tag `v*` mais próxima
     antes de `HEAD^`; se não houver tag anterior, o **primeiro commit**.
     Cada push na `release/*` (por exemplo uma correção) mede de novo o
     acumulado desde a mesma tag.
   - Se nenhum arquivo `*.go` de `api/` mudou desde a base, o workflow
     termina sem rodar o `gremlins`: sem Go no diff ele muta o módulo
     inteiro. O filtro é por `*.go` e não por `api/`, porque mudança só em
     SQL, migração ou `go.mod` cairia no mesmo caso.
2. **O PR não roda mutação.** O job `api` volta a ter só build, lint e
   testes (cerca de 4 min). O passo de mutação sai do `ci.yml`, assim como
   o `fetch-depth: 0`, que só ele usava.
3. **O autor continua responsável** pelo código que escreve (AGENTS.md
   §11): `make -C api mutation` roda localmente em segundos num diff
   pequeno e é a forma de achar mutante vivo antes do release. Nada da
   CI verifica isso no PR.
4. **Stryker (frontend) continua fora do CI**, ver "Stryker" abaixo.

### Mutante sobrevivente achado no release

A `release/*` é a única verificação por máquina da mutação Go. Como não há
proteção de branch, ela não bloqueia nada: um release vermelho é um sinal.
A saída do `gremlins` lista cada mutante vivo com arquivo e linha.

- **Quem corrige.** Quem abriu a `release/*` faz a triagem. Para cada
  mutante vivo: achar o autor com `git blame -L <linha>,<linha> <arquivo>`
  (ou `git log <base>..HEAD -- <arquivo>`) e abrir uma issue no Linear,
  atribuída a esse autor, com arquivo, linha, tipo de mutador e PR de
  origem. Mutante equivalente leva a justificativa na issue, como na regra
  do §11.
- **Como corrige.** Com um PR só de testes, aberto contra a `release/*`
  (se o release ainda não foi para a `main`) ou contra a `develop` (se já
  foi). O push seguinte na
  `release/*` mede de novo e mostra se o mutante morreu. Não se baixa o
  limite nem se exclui código em `.gremlins.yaml` para o release passar.
- **Prazo.** Antes de publicar a tag do release; se o release já saiu,
  antes do próximo. A tag só é criada com o workflow da `release/*` verde
  ou com cada mutante vivo registrado em issue.
- **Custo da escolha.** Um mutante nasce num PR e só aparece no release,
  com vários PRs misturados. É o preço de tirar os 22 min de todo PR; a
  triagem com `git blame` existe para devolver cada achado ao autor.
  Quando o repositório tiver plano com proteção de branch, exigir o
  workflow como check da `release/*` vira bloqueio de verdade; isso não
  faz parte desta decisão.

### Custo de tempo

| Situação | Antes | Depois |
|----------|-------|--------|
| PR (com ou sem Go) | ~26 min (22 de mutação + ~4) | ~4 min |
| Push em `release/*` | não existia | mutação do acumulado desde a tag anterior, no máximo ~22 min (o módulo inteiro), em job próprio |

Os números de "antes" e do módulo inteiro são medidos (PR #98, 917
mutantes). O tempo de um push em `release/*` depende do tamanho do
acumulado e só se confirma no GitHub Actions; o limite do job é 60 min.

### Stryker (frontend)

O Stryker (`npm run test:mutation`, `web/stryker.config.mjs`) existe
no repositório mas **não roda no CI**, e esta decisão **não o coloca lá**.
A frase do §11 "a CI roda os dois" estava errada na prática para o
frontend e é corrigida: a mutação do frontend é obrigação do autor do
PR, rodada localmente, e não é verificada por máquina.

A decisão sobre rodar o Stryker no CI fica com a
[JBK-127](https://linear.app/jbksystems/issue/JBK-127/o3d-teste-de-mutacao-stryker-nos-utilitarios-da-vista-3d),
que mede o Stryker nos utilitários da vista 3D e conhece o custo real.
A política aqui é o ponto de partida: se o Stryker entrar no CI, entra
também só em `release/*`, sobre o acumulado desde a tag, e não em todo PR.

## Alternativas

- **Pular o passo do PR só quando não há Go (opção 1 da issue):** foi a
  primeira versão deste ADR, combinada com o release. Mantinha o gate de
  80% no PR com Go, que é rápido (o diff é filtrado). Descartada por
  decisão do dono: a mutação roda apenas em `release/*`.
- **Release por tag `v*` em vez de branch `release/*`:** a tag sai depois
  do código pronto, então o resultado chegaria tarde demais para corrigir
  antes de publicar. A branch dá o resultado antes da tag.
- **Agendada, noturna ou semanal, com issue automática (opção 3):**
  roda mesmo sem mudança e precisa de um dono para a issue gerada.
  Pode ser revisitada se os releases ficarem raros.
- **Corrigir o filtro do `gremlins`:** a ferramenta é externa e travada
  em v0.6.0; o filtro por arquivo Go no workflow contorna a falha sem
  manter um fork.
- **Checar o diff dentro do `Makefile` (`make mutation`):** protegeria
  também a execução local, mas o gate fica melhor visível no workflow, e o
  `Makefile` continua só com o comando que mede.

## Consequências

- PR termina o job `api` em cerca de 4 min, tenha Go ou não.
- Regressão de teste fraco em Go deixa de ser barrada no PR e só aparece
  na `release/*`. O release acumula esse risco; a triagem acima é o
  controle.
- O workflow de release pode ficar vermelho; a resposta é a triagem,
  não desfazer a branch.
- O workflow só se prova no GitHub Actions, depois do merge:
  `workflow_dispatch` só aparece com o arquivo na branch padrão, e a
  `release/*` só roda o workflow se ele já existir nessa branch (cortar a
  `release/*` a partir da `develop` depois do merge deste PR na `develop`).
- AGENTS.md §11 e §13 passam a descrever essa política; o ADR 0002 ganha
  uma nota de que o item 4 foi substituído em parte por este.

## Atualização (2026-11-15): fluxo de release com `develop`

O repositório passou a ter a `develop` como branch de desenvolvimento
(AGENTS.md §14, "Branches"). A decisão desta ADR continua: a mutação Go roda
**só em `release/*`**, nunca no PR de feature. O que muda é onde a
`release/*` nasce e para onde vai.

1. A `release/AAAA-MM-DD` (por exemplo `release/2026-11-15`) é criada a
   partir de `origin/develop`. Features e correções comuns entram na
   `develop`, que não roda mutação.
2. O push em `release/*` dispara o `mutation-release.yml` (gatilho
   inalterado). Esse check aparece no PR da release para a `main`, e é nele
   que se faz a triagem da seção "Mutante sobrevivente achado no release".
3. Com o workflow verde, ou com cada mutante vivo registrado em issue, o PR
   é mesclado na `main`.
4. Um PR de **backport** leva a `main` de volta para a `develop`. A tag
   `v*` é gerada a partir da `main`, e a base da próxima mutação (tag
   anterior) continua válida porque a tag está na `main`, que a `develop`
   recebe pelo backport.
5. A API é publicada no Render e o web na Vercel a partir do último commit
   da `main`.

**Hotfix** (`hotfix/*`, a partir da `main`, PR para a `main`) não passa pela
`release/*` e não roda mutação; volta para a `develop` pelo mesmo PR de
backport. É a única exceção à regra "mutação só em `release/*`", e vale
porque um hotfix é pequeno e urgente. O autor roda `make -C api mutation`
localmente (§11).

As automações que usavam a `main` como base passaram a usar a `develop`
(`ci.yml`, `check-migrations.sh`, hooks, `MUTATION_BASE` do Makefile). Nada
disso altera o `mutation-release.yml`: o gatilho `release/**` e a base
"tag anterior" já independem do nome da branch de desenvolvimento.
