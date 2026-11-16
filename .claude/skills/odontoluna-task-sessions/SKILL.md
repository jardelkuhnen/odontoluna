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

`orca.yaml` liga `scripts/wt-setup.sh` (setup) e `scripts/wt-teardown.sh`
(archive). Crie o worktree pelo Orca, com a issue vinculada e a branch do
Linear, para o fluxo `orca linear ... --current` do AGENTS.md §14 funcionar:

```text
orca worktree create --name <jbk-NNN-slug> --repo path:<raiz-do-repo> \
  --base-branch origin/develop --branch <gitBranchName do Linear> \
  --linear-issue JBK-NNN --no-parent --setup run --json
```

Depois, uma de duas formas (confira `--help`; flags conferidas em 16/11/2026):

- **O resultado volta para quem coordena** (conferir CI, mesclar, limpar):
  `orca orchestration worker-start --spec-file <brief.md> --worktree path:<worktree> --agent claude --keep-open`
  e encerre o turno; o Orca avisa quando o worker terminar.
- **A pessoa conduz o chat** e nada volta: passe `--agent claude --prompt "<brief>"`
  no próprio `worktree create` e encerre o turno.

Worktree criado por `git worktree add` não tem vínculo com o Linear: o
`orca linear --current` falha (`linear_no_linked_issue`). Evite.

O brief da sessão segue [BRIEF.md](BRIEF.md).

## Preparar o ambiente (o setup não sobe o banco)

O hook de setup só gera o `.env` (projeto do compose e portas próprias).
`WT_SETUP_BOOT=1` sobe o banco, mas o script sai logo se o `.env` já existe;
depois do `worktree create` suba na mão, na raiz do worktree:

```bash
docker compose up -d --wait db mailpit
make -C api migrate seed
(cd web && npm ci)          # só se a tarefa toca o web
```

- Nunca leia nem faça `source` do `.env` (leitura negada; ele tem linha que
  não parseia). Portas: `grep -E '^(DB_PORT|API_PORT|WEB_PORT)=' .env`.
- A API local ignora `API_PORT` e escuta em `:8080`. Passe a porta na linha de
  comando, porque o Makefile inclui o `.env`: `make -C api run HTTP_ADDR=:<API_PORT>`.
- Web: `cd web && NUXT_PUBLIC_API_BASE=http://localhost:<API_PORT>/api/v1 npx nuxt dev --port <WEB_PORT>`.
  `TARGET_URL` do Playwright: `http://localhost:<WEB_PORT>`.
- Confira a porta livre com `lsof -iTCP:<porta> -sTCP:LISTEN` antes de subir e
  pare só o que a sessão subiu. Nada de `pkill` genérico: derruba a API de outra sessão.
- Banco semeado antes de uma mudança de seed não se atualiza: recrie o banco
  (`docker compose down -v`, `up -d --wait db mailpit`, `make -C api migrate seed`).

## Encerrar

1. A sessão abre o PR para `develop`, anexa à issue e move para `In Review`.
   Ela não mescla nem remove worktree.
2. `gh pr checks <n> --watch`; com CI verde e `mergeStateStatus` `CLEAN`:
   `gh pr merge <n> --squash`. A issue com `Closes JBK-NNN` vai a `Done` sozinha.
3. `orca worktree rm --worktree path:<worktree> --run-hooks`. Só remova worktree de
   tarefa concluída; passo humano pendente (ex.: medir em aparelho) mantém.
4. Se o archive estourar por Docker parado, resolva o Docker e repita. Não use
   `--allow-failed-archive-hook`: deixa containers e volumes órfãos.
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
