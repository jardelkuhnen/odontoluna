# Ambiente de desenvolvimento

Comandos completos, ambiente por worktree, sessões do Orca e armadilhas
locais (antigas §12 e parte da §14 do [`AGENTS.md`](../AGENTS.md)).

## Comandos

```bash
docker compose up -d                  # db, mailpit, api, web
make -C api migrate                   # goose up
make -C api migration name=<nome>     # nova migração (versão por timestamp)
make -C api sqlc                      # gera internal/db
make -C api seed                      # dados de demonstração
make -C api build                     # compila cmd/* em api/bin/
make -C api run                       # sobe a API (HTTP_ADDR=:<porta> para trocar)
make -C api test                      # testes backend (unidade + integração)
make -C api test-unit                 # só unidade, sem banco
make -C api mutation                  # gremlins no diff contra a branch-base
make -C api bench                     # benchmarks da API (docs/benchmarks.md)
make -C api lint                      # vxlint (lê api/.golangci.yml; ADR 0017)
cd web && npm run dev | npm run lint | npm run test | npm run e2e
cd web && npm run test:mutation       # Stryker incremental
```

Login de demonstração: `admin@demo.odontoluna.dev` / `demo1234`.

## Testcontainers no Colima (macOS)

Os testes de integração sobem Postgres com testcontainers. No Colima o
socket do host (`~/.colima/default/docker.sock`) não existe dentro da VM,
então o Ryuk (reaper) falha ao montá-lo (`error while creating mount source
path ... operation not supported`) e o testcontainers não acha o Docker sem
`DOCKER_HOST`. Configure no shell:

```bash
export DOCKER_HOST=unix://$HOME/.colima/default/docker.sock
export TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE=/var/run/docker.sock
```

Mesmo sem o Ryuk, `testutil.Main` remove o container no fim de cada pacote
(declaração do `TestMain` em [testing.md](testing.md)).
Conferir vazamento: `docker ps -a --filter label=org.testcontainers=true`.

`colima restart` derruba todos os containers da máquina: só com autorização.

## Ambiente por worktree

Cada worktree tem seu próprio projeto do compose (`odl-<slug>`) e portas
próprias, para várias subirem ao mesmo tempo. O `orca.yaml` liga os hooks:

- `scripts/wt-setup.sh` (setup) gera o `.env` com `COMPOSE_PROJECT_NAME`,
  `DB_PORT`, `API_PORT`, `WEB_PORT`, `SMTP_PORT`, `MAILPIT_UI_PORT`,
  `DATABASE_URL`, `APP_URL` e `NUXT_PUBLIC_API_BASE`. Com `WT_SETUP_BOOT=1`
  também sobe db + mailpit e roda `migrate seed`.
- `scripts/wt-teardown.sh` (archive) faz `docker compose down -v
  --remove-orphans` e remove containers, volumes e redes sobrando do projeto.

```bash
orca worktree create --name <nome> --setup run   # roda o setup
orca worktree rm --worktree <seletor> --run-hooks # roda o archive antes de remover
```

Em worktree, use as portas do `.env` (`web`: `WEB_PORT`, `TARGET_URL` do
Playwright: `http://localhost:$WEB_PORT`) e nunca suba o compose sem
`COMPOSE_PROJECT_NAME` (rode na raiz da worktree, onde o `.env` o define).
Sem `.env` valem as portas padrão (5432, 1025, 8025, 8080, 3000), como no
checkout principal.

- A API local ignora `API_PORT` e escuta em `:8080`; passe a porta na linha de
  comando (o Makefile inclui o `.env`): `make -C api run HTTP_ADDR=:<API_PORT>`.
  Web: `cd web && NUXT_PUBLIC_API_BASE=http://localhost:<API_PORT>/api/v1 npx
  nuxt dev --port <WEB_PORT>`.
- Banco semeado antes de uma mudança de seed não se atualiza: recrie com
  `bash scripts/wt-teardown.sh` (mantém o `.env`), `docker compose up -d
  --wait db mailpit` e `make -C api migrate seed`.

## Sessões por tarefa (skill `orca-task-sessions`)

Lançamento, modelo de brief e encerramento vêm da skill do plugin
`dev-harness`; os parâmetros vêm do `projects.yaml` (`base_branch: develop`).
Específico do OdontoLuna:

- No máximo **2 sessões pesadas por vez** (testes, mutação, Docker): com 4 em
  paralelo a máquina chegou a load average 173 e testes estouraram tempo.
- Crie o worktree com `--setup skip` e rode `WT_SETUP_BOOT=1 bash
  scripts/wt-setup.sh` na raiz dele antes de lançar a sessão (e
  `(cd web && npm ci)` se a tarefa toca o web). O hook rodaria o setup sem
  `WT_SETUP_BOOT` e, com o `.env` já criado, o script sai cedo e nunca sobe o
  banco; rodar de novo depois não faz nada.
- O hook `Stop` roda a suíte do web e estoura 30 s sob carga: rode o teste
  sozinho, confirme e deixe a carga baixar; não afrouxe teste nem contorne
  o hook.

## CI

Todo job do CI usa `runs-on: ${{ vars.CI_RUNNER || 'ubuntu-latest' }}`; com
`CI_RUNNER=odontoluna-mac` roda no runner self-hosted do Mac. Por isso os
scripts em `scripts/` precisam funcionar em Linux e macOS (bash 3.2,
utilitários BSD). Detalhes em
[runbooks/ci-runner-mac.md](runbooks/ci-runner-mac.md).

O workflow (`.github/workflows/ci.yml`) tem `concurrency` com
`cancel-in-progress` por PR: um push novo cancela a run anterior do mesmo
PR. Filtros de caminho: PR ou push só em `api/` roda `changes` +
`guardrails` + `api`; só em `web/` roda `changes` + `web`; só em docs
(`docs/**`, `*.md`) não dispara o workflow. O job `bench` não roda em PR
nem na `develop`: só em GitHub Release e em `workflow_dispatch`. Quando a
mudança toca `api/`, o agente roda o bench localmente
([benchmarks.md](benchmarks.md)).

