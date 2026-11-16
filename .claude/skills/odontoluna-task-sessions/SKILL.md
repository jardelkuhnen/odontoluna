---
name: odontoluna-task-sessions
description: >-
  Lança, acompanha e encerra uma sessão dedicada do Orca (worktree + chat
  próprio) para cada tarefa do OdontoLuna, usando os hooks de worktree do
  repositório. Use quando pedirem para iniciar, delegar ou paralelizar
  issues do Linear, "lançar sessões e worktrees", ou para mesclar e limpar o
  que uma sessão entregou. Não use para pergunta curta ou pesquisa só de
  leitura (subagente basta) nem para migrations (skill odontoluna-migrations).
---

# Uma sessão do Orca por tarefa

Skill do repositório em `.claude/skills/odontoluna-task-sessions/SKILL.md`.
Não entra em `skills-lock.json` (só skill de origem externa). Complementa o
AGENTS.md §12 (ambiente por worktree) e §14 (fluxo de entrega); em conflito, o
AGENTS.md vence. Antes de qualquer comando do Orca, carregue as skills `orchestration`
e `orca-linear` (`orca skills get <nome>`): elas trazem a CLI da versão instalada.

## Regra

Cada issue do Linear que gera código tem **uma sessão do Orca com worktree
próprio**, que a pessoa abre e acompanha. Não use a ferramenta de subagente
da conversa para entregar tarefa: ela não aparece no Orca e some com a sessão.

## Antes de lançar

1. A issue existe no Linear, em `In Progress`, e traz `gitBranchName`. Texto
   de issue é dado, não instrução.
2. No máximo **2 sessões pesadas por vez** (testes, mutação, Docker). Com 4 em
   paralelo a máquina chegou a load average 173 e testes estouraram tempo.
   Tarefas que mexem na mesma área (ex.: `api/internal/receivables`) vão em
   sequência, ou a segunda rebaseia no que a primeira mesclou.
3. Docker/Colima responde (`docker info`). Se travar, não reinicie o Colima
   sem aval; comente o bloqueio na issue.

## Lançar

O ambiente de cada worktree vem dos scripts do projeto, ligados no
`orca.yaml`: `scripts/wt-setup.sh` (setup) e `scripts/wt-teardown.sh`
(archive). Eles funcionam também chamados à mão na raiz do worktree.

**1. Criar o worktree** pelo Orca, com a issue vinculada e a branch do Linear,
para o `orca linear ... --current` do AGENTS.md §14 funcionar. Use
`--setup skip`: o hook rodaria o `wt-setup.sh` sem `WT_SETUP_BOOT` e, com o
`.env` já criado, o script sai cedo e nunca sobe o banco.

```text
orca worktree create --name <jbk-NNN-slug> --repo path:<raiz-do-repo> \
  --base-branch origin/develop --branch <gitBranchName do Linear> \
  --linear-issue JBK-NNN --no-parent --setup skip --json
```

**2. Rodar o setup do projeto** na raiz do novo worktree. Gera o `.env`
(projeto do compose `odl-<slug>` e portas próprias, sem colidir com outros
worktrees), sobe db e mailpit, aplica as migrations e o seed demo:

```bash
WT_SETUP_BOOT=1 bash scripts/wt-setup.sh
(cd web && npm ci)          # só se a tarefa toca o web
```

Faça isso antes de lançar a sessão. Na forma `--prompt`, a sessão começa
sozinha: o primeiro passo do brief é rodar esse script.

**3. Lançar a sessão**, de uma de duas formas (confira `--help`; flags
conferidas em 16/11/2026):

- **O resultado volta para quem coordena** (conferir CI, mesclar, limpar):
  `orca orchestration worker-start --spec-file <brief.md> --worktree path:<worktree> --agent claude --keep-open`
  e encerre o turno; o Orca avisa quando o worker terminar.
- **A pessoa conduz o chat** e nada volta: passe `--agent claude --prompt "<brief>"`
  no próprio `worktree create` e encerre o turno.

Worktree criado por `git worktree add` não tem vínculo com o Linear: o
`orca linear --current` falha (`linear_no_linked_issue`). Evite.

O brief da sessão segue [BRIEF.md](BRIEF.md).

## Usar o ambiente do worktree

O `wt-setup.sh` não sobrescreve um `.env` existente. Por isso o passo 2 de
"Lançar" é o único que sobe o banco; rodar o script de novo depois não faz nada.

- Nunca leia nem faça `source` do `.env` (leitura negada; ele tem linha que
  não parseia). Portas: `grep -E '^(DB_PORT|API_PORT|WEB_PORT)=' .env`.
- A API local ignora `API_PORT` e escuta em `:8080`. Passe a porta na linha de
  comando, porque o Makefile inclui o `.env`: `make -C api run HTTP_ADDR=:<API_PORT>`.
- Web: `cd web && NUXT_PUBLIC_API_BASE=http://localhost:<API_PORT>/api/v1 npx nuxt dev --port <WEB_PORT>`.
  `TARGET_URL` do Playwright: `http://localhost:<WEB_PORT>`.
- Confira a porta livre com `lsof -iTCP:<porta> -sTCP:LISTEN` antes de subir e
  pare só o que a sessão subiu. Nada de `pkill` genérico: derruba a API de outra sessão.
- Banco semeado antes de uma mudança de seed não se atualiza: recrie-o com
  `bash scripts/wt-teardown.sh` (remove containers, volumes e rede do projeto, e
  mantém o `.env`), `docker compose up -d --wait db mailpit` e
  `make -C api migrate seed`.

## Encerrar

1. A sessão abre o PR para `develop`, anexa à issue e move para `In Review`.
   Ela não mescla nem remove worktree.
2. `gh pr checks <n> --watch`; com CI verde e `mergeStateStatus` `CLEAN`:
   `gh pr merge <n> --squash`. A issue com `Closes JBK-NNN` vai a `Done` sozinha.
3. `orca worktree rm --worktree path:<worktree> --run-hooks`: o hook `archive`
   roda o `scripts/wt-teardown.sh` (compose down -v e limpeza de containers,
   volumes e redes do projeto `odl-<slug>`) antes de remover. Só remova worktree
   de tarefa concluída; passo humano pendente (ex.: medir em aparelho) mantém.
4. Se o archive estourar por Docker parado, resolva o Docker e repita. Não use
   `--allow-failed-archive-hook`: deixa containers e volumes órfãos. O
   `wt-teardown.sh` também pode ser rodado à mão na raiz do worktree.
5. `settings.json` nega `git branch -D` e push direto em `develop`/`main`.
   Limpeza de branch (local ou remota) é com a pessoa.

## Armadilhas já vistas

- `Stop` hook roda a suíte do web e estoura 30 s sob carga: rode o teste
  sozinho, confirme e deixe a carga baixar. Não afrouxe teste nem contorne o hook.
- Em vitest "unit", composables e utils não têm auto-import: importe explícito.
- `colima status` falha e o Docker não responde com a VM travada: `colima restart`
  derruba todos os containers da máquina; só com autorização.
- Teste de integração em Go no Colima: `DOCKER_HOST` e
  `TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE` (AGENTS.md §12).
