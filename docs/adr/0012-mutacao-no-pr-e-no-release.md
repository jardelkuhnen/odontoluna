# ADR 0012 — Teste de mutação: no PR só com Go, e no release sobre o acumulado

- **Status:** aceito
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
termina em cerca de 14 s. Com mudança só de comentário, todos os 2181
mutantes ficam `SKIPPED` e o alvo passa pelo caso "nenhum mutante
coberto" do `Makefile`.

Ou seja, o custo de 22 min não protege nada nos PRs sem Go: é o módulo
todo sendo medido de novo, a cada push.

O dono do projeto também quer a mutação rodando num release, quando já
há vários PRs mergeados, e não em todo PR. Há uma tag (`v1.0.0`).
O repositório não tem proteção de branch (a API devolve 403 por falta de
plano): hoje o gate vale por convenção, e nada impede o merge com CI
vermelho.

## Decisão

Estratégia híbrida (opção 4 da issue):

1. **No PR (`ci.yml`, job `api`)**, o passo de mutação roda **só se o PR
   alterar arquivo Go em `api/`**:
   `git diff --name-only origin/<base>...HEAD -- 'api/*.go'` com saída
   não vazia. Nesse caso nada muda: `make mutation`, eficácia ≥ 80% sobre
   o código alterado. Sem Go, o passo é pulado.
   - O filtro é por `*.go` e não por `api/`: mudança só em SQL, migração
     ou `go.mod` não gera mutante, e o `gremlins` cairia no caso de não
     filtrar. Teste (`_test.go`) conta como Go: pode matar mutante antigo
     e é barato (o diff continua filtrado).
2. **No release (`mutation-release.yml`)**, um workflow roda em push de tag
   `v*` e em `workflow_dispatch` (entrada `base`, para testar sem criar
   tag). Ele roda `make mutation MUTATION_BASE=<base>` sobre o diff
   **desde a tag anterior** e reprova abaixo de 80%.
   - Base: a entrada `base`, se informada; senão a tag `v*` mais próxima
     antes de `HEAD^`; se não houver tag anterior, o **primeiro commit**.
   - Com o mesmo filtro do item 1, o workflow termina sem rodar o
     `gremlins` se não houve arquivo Go alterado desde a base.
3. **Stryker (frontend) continua fora do CI**, ver "Stryker" abaixo.

### Mutante sobrevivente achado só no release

O release não bloqueia nada que já foi mergeado e, como não há proteção de
branch, também não impede a tag (ela já existe quando o workflow roda).
O que ele entrega é a **lista de mutantes vivos do acumulado**, com
arquivo e linha na saída do `gremlins`.

- **O que o release pega.** Como o PR com Go continua com o gate de 80%,
  o release acumulado cobre o que o gate do PR não vê: mudança
  mergeada com o CI vermelho (sem proteção de branch), interação entre
  PRs (um teste apagado ou um código novo que muda a cobertura de linhas
  de outro PR) e o comportamento do `gremlins` ao medir o diff inteiro
  de uma vez. Espera-se poucos achados; se aparecerem muitos, o gate do
  PR está furado e isso vira o problema a corrigir.
- **Quem corrige.** Quem corta o release (quem criou a tag) é dono da
  triagem. Para cada mutante vivo: achar o autor com
  `git blame -L <linha>,<linha> <arquivo>` (ou
  `git log <base>..<tag> -- <arquivo>`) e abrir uma issue no Linear,
  atribuída a esse autor, com o arquivo, a linha, o tipo de mutador e o PR
  de origem. Se o mutante for equivalente, a justificativa vai na issue e
  no PR que a fecha, como na regra do §11.
- **Como corrige.** Com um PR só de testes. Esse PR muda Go e passa pelo
  gate do item 1, então prova que o mutante morreu. Não se baixa o limite
  nem se exclui código em `.gremlins.yaml` para o release passar.
- **Prazo.** Antes do próximo release. Mutante vivo sem issue aberta no
  release seguinte conta como falha de processo, não de código.
- **Sem proteção de branch,** o release vermelho é um sinal, não um
  bloqueio. Quando o repositório tiver plano com proteção de branch,
  exigir o job `api` do PR como check obrigatório fecha a brecha da
  mudança mergeada com CI vermelho; isso não faz parte desta decisão.

### Custo de tempo

| Situação | Antes | Depois |
|----------|-------|--------|
| PR só de `web`, docs ou SQL | ~26 min (22 de mutação + ~4) | ~4 min |
| PR com Go | ~26 min | ~4 min + mutação do diff (segundos a poucos minutos; 22 min só se o diff tocar o módulo todo) |
| Release | não existia | mutação do acumulado desde a tag anterior, no máximo ~22 min (o módulo inteiro), em runner separado, sem atrasar PR |

Os números de "antes" e do módulo inteiro são medidos (PR #98, 917
mutantes). Os de "depois" para PR com Go e para o release dependem do
tamanho do diff e só se confirmam no GitHub Actions.

### Stryker (frontend)

O Stryker (`npm run test:mutation`, `web/stryker.config.mjs`) existe
no repositório mas **não roda no CI**, e esta decisão **não o coloca lá**.
A frase do §11 "a CI roda os dois" estava errada na prática para o
frontend e é corrigida: hoje a mutação do frontend é obrigação do autor do
PR, rodada localmente, e não é verificada por máquina.

A decisão sobre rodar o Stryker no CI fica com a
[JBK-127](https://linear.app/jbksystems/issue/JBK-127/o3d-teste-de-mutacao-stryker-nos-utilitarios-da-vista-3d),
que mede o Stryker nos utilitários da vista 3D e conhece o custo real.
A política aqui é o ponto de partida dessa conversa: se o Stryker entrar no CI,
usar a mesma forma (no PR só quando há arquivo de lógica do `web` alterado;
no release sobre o acumulado desde a tag), e não em todo PR.

## Alternativas

- **Só pular o passo sem Go (opção 1):** resolve o desperdício, mas
  deixa de lado o pedido do dono de ter uma rede de segurança sobre o
  acumulado.
- **Só no release, sem gate no PR (opção 2):** o mutante vivo chegaria ao
  release longe de quem o causou, com vários PRs misturados, e a
  correção virava limpeza em lote. Manter o gate do PR com Go custa
  pouco (o diff é filtrado) e preserva a correção na hora.
- **Agendada, noturna ou semanal, com issue automática (opção 3):**
  roda mesmo sem mudança e precisa de um dono para a issue gerada.
  O release já é um marco natural e não precisa de agendador. Pode ser
  revisitada se os releases ficarem raros.
- **Corrigir o filtro do `gremlins`:** a ferramenta é externa e travada
  em v0.6.0; o filtro por arquivo Go no CI contorna a falha sem manter
  um fork.
- **Checar o diff dentro do `Makefile` (`make mutation`):** protegeria
  também a execução local, mas o gate fica melhor visível no workflow, e o
  `Makefile` continua só com o comando que mede.

## Consequências

- PR sem Go termina o job `api` em cerca de 4 min.
- Duas cópias do mesmo teste "há Go no diff?" (no `ci.yml` e no workflow
  de release), de uma linha cada. Se ele mudar, mudar nos dois.
- O release pode ficar vermelho depois de a tag existir. A resposta é a
  triagem acima, não desfazer a tag.
- A parte do workflow de release (tag e `workflow_dispatch`) só se prova no
  GitHub Actions, depois do merge: o `workflow_dispatch` só aparece
  quando o arquivo está na branch padrão.
- AGENTS.md §11 e §13 passam a descrever essa política; o ADR 0002 ganha
  uma nota de que o item 4 foi substituído em parte por este.
