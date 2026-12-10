# AGENTS.md — OdontoLuna

SaaS de gestão para clínicas odontológicas **brasileiras** (CPF/CNPJ, CRO,
CEP, BRL, PIX, fuso `America/Sao_Paulo`), várias clínicas na mesma
instalação. Interface em **pt-BR**; código, banco e commits em **inglês**.

Este arquivo é o índice operacional: regras invioláveis, comandos essenciais
e onde está o detalhe. Vale para pessoas e agentes e vence qualquer outro
documento em caso de conflito.

## Stack em uma linha

API Go 1.27+ (`chi`, `pgx/v5`, `sqlc`, `goose`) sobre PostgreSQL 16; web Nuxt
4 + Nuxt UI 4 + TypeScript strict; Docker Compose local. Dependência nova só
com justificativa no PR. Detalhe: [docs/architecture/backend.md](docs/architecture/backend.md).

## Regras invioláveis

### Multi-tenancy (pior bug possível: vazamento entre clínicas)

1. Toda tabela de negócio tem `clinic_id uuid not null references clinics(id)`
   e índice por `clinic_id`. Cada usuário pertence a uma clínica.
2. O `clinic_id` vem **somente do token** (`auth.ClinicID(ctx)`), nunca do
   corpo, da query string ou da URL.
3. Toda query em `db/queries/*.sql` sobre tabela de negócio tem
   `WHERE clinic_id = @clinic_id`, inclusive `UPDATE` e `DELETE`. Buscar por
   `id` sem `clinic_id` é proibido. Exceção legítima (ex.: login por e-mail)
   leva `-- tenancy: exempt <motivo>` dentro da query; o mesmo comentário, na
   linha anterior à `create table`, isenta uma tabela na migração
   (`scripts/check-tenancy.sh` confere).
4. **Todo endpoint novo tem teste de isolamento** com `testutil.TwoClinics(t)`:
   a clínica B não lê, altera nem lista dados da A (404 por id, lista vazia).

### Segurança e dados

- Nunca ler, imprimir, logar ou commitar segredos ou `.env`
  (`NEW_RELIC_LICENSE_KEY` inclusive). Testes usam valores fictícios.
- Nunca force push, nunca push direto em `develop`/`main`, nunca desligar
  hooks ou validações.
- **LGPD:** nenhum CPF, telefone, nome de paciente ou dado clínico em log,
  atributo de transação, nome de segmento ou mensagem de erro; use ids.
- Nada de paciente é apagado: arquivamento com `archived_at`.
- Papéis fixos `admin`, `dentist`, `reception`; o backend garante o acesso
  (`auth.RequireRole`), o frontend só esconde. Matriz em
  [docs/api-conventions.md](docs/api-conventions.md#papéis-por-área).

### Arquitetura

- Pacote por domínio, camadas `handler → service → repository → db`, nunca o
  contrário. Um domínio usa o **service** de outro, nunca repository ou
  handler. `platform` não importa domínio. Sem interfaces de uma
  implementação só, sem barramento de eventos.
- Propague o `ctx` da requisição até o banco e os clientes HTTP; log com
  `slog.*Context`. New Relic é opt-in e nil-safe.
- Dinheiro em centavos `int64` (nunca `float`); instantes em RFC 3339 UTC.

### Banco e migrações

- Migração nova só com `make -C api migration name=<nome>` (versão por
  timestamp, maior que a maior da branch-base), com `-- +goose Down`
  funcional. Migração mesclada nunca é editada.
- Depois de mexer em `db/queries` ou migrações: `make -C api sqlc`.
  `api/internal/db` é gerado: não editar à mão.

### Branches

- Feature, fix, docs e chore saem de `origin/develop` e voltam por PR para
  `develop`. `main` só recebe release (`release/AAAA-MM-DD`) e hotfix
  (`hotfix/*`, que volta à `develop` por backport). Na dúvida, não é hotfix.
- Merge, backport, tag e deploy são da pessoa, nunca do agente.

## Comandos essenciais

```bash
docker compose up -d                     # db, mailpit, api, web (em worktree: na raiz, com o .env)
make -C api migrate seed                 # goose up + dados de demonstração
make -C api test lint                    # backend (unidade + integração) e vxlint (ADR 0017)
make -C api test-unit                    # só unidade, sem banco
make -C api bench                        # benchmarks da API (docs/benchmarks.md)
make -C api mutation                     # gremlins no diff (MUTATION_BASE=origin/develop em worktree)
cd web && npm run lint && npm run test   # frontend
cd web && npm run test:mutation          # Stryker incremental
```

Login de demonstração: `admin@demo.odontoluna.dev` / `demo1234`. Lista
completa, portas por worktree e Colima em
[docs/dev-environment.md](docs/dev-environment.md).

## Pronto quando (toda tarefa)

- [ ] Camadas e dependências respeitadas; `ctx` propagado, sem dado pessoal
      em log ou segmento.
- [ ] Toda query de negócio filtra por `clinic_id`; teste de isolamento
      incluído.
- [ ] Testes de unidade para toda lógica nova ou alterada; testes de service
      e handler para casos de uso e endpoints ([docs/testing.md](docs/testing.md)).
- [ ] `make -C api test lint` e `npm run lint test` verdes.
- [ ] Mutação no código alterado com eficácia ≥ 80%, rodada localmente e
      registrada na descrição do PR (o pipeline não roda).
- [ ] Quando a mudança toca `api/`: `make -C api bench` (ou `make bench` na
      raiz), comparação com a base via `scripts/bench-compare.sh` e o
      resultado na evidência do PR. O CI não roda bench em PR nem na
      `develop` ([docs/benchmarks.md](docs/benchmarks.md)).
- [ ] Migração com `Down` funcional; `make -C api sqlc` rodado.
- [ ] Tela nova ou alterada usa o design system e foi verificada no
      navegador com a skill `playwright-skill` ([docs/frontend.md](docs/frontend.md)).
- [ ] Seed de demo atualizado quando a entrega cria dados novos.
- [ ] `.feature` da área em `docs/qa/features` atualizado quando o
      comportamento da tela muda.
- [ ] Commits em Conventional Commits com `Refs: JBK-N`
      ([docs/git-workflow.md](docs/git-workflow.md#commits)).

## Trabalho com agentes

- Uma tarefa por agente, numa worktree e branch próprias. Não alterar
  arquivos fora da lista da tarefa; se precisar, parar e reportar.
- Arquivos compartilhados (`internal/server`, `db/migrations`, `sqlc.yaml`,
  `platform/*`, `components/ui/*`) só mudam em tarefas que os listem.
- Decisão de arquitetura nova (dependência, padrão, exceção a este arquivo):
  ADR em `docs/adr/NNNN-titulo.md` antes de implementar.
- Na dúvida entre duas soluções, a mais simples que cumpre o "Pronto quando".
- Se a mudança toca `api/`, o agente roda `make -C api bench` (ou `make bench`
  na raiz) localmente, compara com a branch-base com `scripts/bench-compare.sh`
  e inclui a tabela (e quaisquer avisos) na evidência do PR. O job `bench` do
  CI só roda em GitHub Release (`release: published`) e em `workflow_dispatch`.
- Guardrails: hooks em `.claude/settings.json` bloqueiam edições proibidas;
  o hook `Stop` do plugin `dev-harness` (1.3.0+) roda os verificadores Go/TS
  do plugin e depois `scripts/verify.sh` (tenancy, migrações, drift do sqlc)
  e impede encerrar com algo vermelho. Ver
  [ADR 0001](docs/adr/0001-guardrails-agentes.md). Quando um
  hook reclamar, corrija a causa; não contorne nem edite `scripts/` sem
  tarefa que os liste.

## Onde encontrar

| Assunto | Onde |
|---------|------|
| Stack, estrutura, camadas, DI, transações, erros, New Relic | [docs/architecture/backend.md](docs/architecture/backend.md) |
| Rotas, envelopes, status HTTP, tipos, auth e matriz de papéis | [docs/api-conventions.md](docs/api-conventions.md) |
| Convenções de tabela e migrações | [docs/database.md](docs/database.md) |
| Frontend e verificação no navegador | [docs/frontend.md](docs/frontend.md) |
| Design system (tokens, princípios, componentes) | [docs/design-system.md](docs/design-system.md) |
| Testes de unidade, integração e mutação | [docs/testing.md](docs/testing.md) |
| Comandos, worktree, Colima, sessões, CI | [docs/dev-environment.md](docs/dev-environment.md) |
| Branches, release, hotfix, fluxo Linear, commits | [docs/git-workflow.md](docs/git-workflow.md) |
| Glossário pt-BR → código | [docs/glossary.md](docs/glossary.md) |
| Decisões de arquitetura | [docs/adr/README.md](docs/adr/README.md) |
| Produto e plano | [docs/rfc/0001-produto.md](docs/rfc/0001-produto.md), [docs/roadmap.md](docs/roadmap.md), [docs/features.md](docs/features.md) |
| Deploy e operação | [docs/deploy-teste.md](docs/deploy-teste.md), [docs/runbooks/](docs/runbooks/) |
| Regressão E2E (Gherkin) | [docs/qa/README.md](docs/qa/README.md), agente `qa-e2e` |

Skills: `odontoluna-migrations` (aplicar/conferir migrations em local ou
teste; nunca produção), `/release` (prepara branch e PR de release); do
plugin `dev-harness`: `orca-linear` (fluxo da issue), `orca-task-sessions`
(sessões por tarefa), `playwright-skill` (verificação de tela),
`security-audit` (modo guia em PR de auth, `clinic_id`, documentos e
pagamentos; auditoria completa só sob pedido, com saída fora do repositório
ou em `security-audit-output/`, que está no `.gitignore`; achados viram
issue no Linear, nunca relatório de exploração commitado).

### Seções antigas

Comentários no código citam `AGENTS.md §N`. Correspondência:

| § | Hoje |
|---|------|
| 1 Produto | topo deste arquivo; [rfc/0001](docs/rfc/0001-produto.md) |
| 3 Stack, 4 Estrutura, 5 Arquitetura | [architecture/backend.md](docs/architecture/backend.md) |
| 6 Multi-tenancy | "Regras invioláveis" acima |
| 7 Auth e papéis, 8 API | [api-conventions.md](docs/api-conventions.md) |
| 9 Banco | [database.md](docs/database.md) |
| 10 Frontend | [frontend.md](docs/frontend.md) |
| 11 Testes | [testing.md](docs/testing.md) |
| 12 Comandos | [dev-environment.md](docs/dev-environment.md) |
| 13 Pronto quando | "Pronto quando" acima |
| 14 Agentes, branches, release | "Trabalho com agentes" acima; [git-workflow.md](docs/git-workflow.md) |
| 15 Glossário | [glossary.md](docs/glossary.md) |
| 16 Commits | [git-workflow.md](docs/git-workflow.md#commits) |
