# Plano de tarefas — MVP

Quebra do [roadmap](../roadmap.md) (Fase 0 → Lançamento) em tarefas para
agentes. Cada tarefa vira uma issue no Linear.

- **Regras de execução:** [`AGENTS.md`](../../AGENTS.md) §13 (pronto quando) e
  §14 (trabalho com agentes). Toda tarefa herda o critério de pronto geral;
  abaixo estão só os critérios específicos.
- **DP** = repositório DentalPin (`/Users/mac01/workspace/dentalpin`), fonte
  de cópia. Tudo que vem de lá é adaptado ao `AGENTS.md` §2.
- **Tamanho:** P ≤ 1 dia · M 1–3 dias · G 3–5 dias (tempo de agente + revisão).
- **Bloqueada por:** a tarefa só começa depois que essas estiverem mescladas
  na `main`.

## Mapeamento para o Linear

| Linear | Origem neste arquivo |
|--------|----------------------|
| Projeto | `OdontoLuna MVP` |
| Milestone | Onda (0 a 5) |
| Issue | Cada `T-NN` (título = `T-NN · Título`) |
| Descrição | Bloco da tarefa (objetivo, arquivos, contrato, pronto quando) |
| Labels | `onda-N`, tipo (`backend`, `frontend`, `infra`, `seed`, `docs`), tamanho (`P`, `M`, `G`) |
| Relações | "Bloqueada por" → *blocked by* |
| Responsável | Agente que executa (atribuído na hora de disparar) |

## Recursos compartilhados

Arquivos que várias tarefas tocam. Regras para evitar conflito entre agentes:

| Recurso | Regra |
|---------|-------|
| `api/db/migrations/` | **Número reservado por tarefa** (tabela abaixo). Nenhuma tarefa cria migração fora do seu número. |
| `api/internal/db/` (gerado) | Nunca resolver conflito à mão: após o rebase, rodar `make -C api sqlc`. |
| `api/internal/server/routes.go` | Cada tarefa de backend adiciona **uma linha** `r.Mount(...)` e a injeção do seu domínio em `server.go`. Nada além disso. |
| `web/app/components/ui/`, `web/app/assets/css/` | Só a T-08 cria. Outras tarefas podem **adicionar** componentes em `ui/` quando listado; nunca alterar os existentes. |
| `web/app/layouts/default.vue` (menu) | Cada tarefa de tela adiciona **uma entrada** de menu. |
| `api/cmd/cli/seed/` | Cada tarefa de seed tem seu próprio arquivo (`seed_<dominio>.go`) e registra uma chamada em `seed.go`. |

### Migrações reservadas

Migração nova usa versão por timestamp (`make -C api migration name=<nome>`,
AGENTS.md §9), não número reservado: a CI reprova versão menor ou igual à
maior da `main`. Os números abaixo ficam só para as migrações já mescladas.

| Nº | Tarefa | Conteúdo |
|----|--------|----------|
| 00001 | T-03 | `clinics`, `users`, `refresh_tokens` |
| 00002 | T-11 | `user_tokens` (verificação de e-mail, reset de senha) |
| 00003 | T-14 | `rooms` |
| 00004 | T-15 | `patients` |
| 00006 | T-22 | `appointments` |
| 00007 | T-23 | `clinic_hours` |
| timestamp | T-24 | `visit_notes` |
| timestamp | T-30 | `quotes`, `quote_items` |
| timestamp | T-34 | `payments` |
| 00012 | T-16 | `procedure_categories`, `procedures` (era 00005; renumerada para ficar depois da 00011, já na `main`) |

---

## Visão geral

| ID | Título | Onda | Tipo | Tam. | Bloqueada por |
|----|--------|------|------|------|---------------|
| T-01 | Bootstrap do repositório e ferramentas | 0 | infra | M | — |
| T-02 | Núcleo da plataforma (config, banco, HTTP, servidor) | 0 | backend | M | T-01 |
| T-03 | Schema base e utilitários de teste | 0 | backend | M | T-02 |
| T-04 | Autenticação e papéis | 0 | backend | M | T-03 |
| T-05 | Utilitários Brasil (CPF, CNPJ, CEP, dinheiro, fuso) | 0 | backend | P | T-01 |
| T-06 | Envio de e-mail | 0 | backend | P | T-02 |
| T-07 | CI no GitHub Actions | 0 | infra | P | T-01 |
| T-08 | Bootstrap do frontend e design system | 0 | frontend | G | T-01 |
| T-09 | Frontend: autenticação, `useApi`, layout e menu por papel | 0 | frontend | M | T-04, T-08 |
| T-10 | CLI: migrate e seed base | 0 | seed | P | T-04 |
| T-11 | Cadastro SaaS, verificação de e-mail e recuperação de senha | 1 | backend | M | T-04, T-05, T-06 |
| T-12 | Dados da clínica | 1 | backend | P | T-04, T-05 |
| T-13 | Equipe (usuários) | 1 | backend | M | T-04 |
| T-14 | Salas | 1 | backend | P | T-04 |
| T-15 | Pacientes | 1 | backend | M | T-04, T-05 |
| T-16 | Catálogo de procedimentos | 1 | backend | M | T-04 |
| T-17 | Catálogo padrão no cadastro da clínica | 1 | backend | P | T-11, T-16 |
| T-18 | Seed: pacientes e catálogo | 1 | seed | P | T-10, T-15, T-16 |
| T-19 | Frontend: cadastro, verificação e senha | 1 | frontend | M | T-09, T-11 |
| T-20 | Frontend: clínica, equipe e salas | 1 | frontend | M | T-09, T-12, T-13, T-14 |
| T-21 | Frontend: pacientes | 1 | frontend | G | T-09, T-15 |
| T-22 | Agenda: consultas | 2 | backend | G | T-14, T-15 |
| T-23 | Horário de funcionamento da clínica | 2 | backend | P | T-04 |
| T-24 | Nota da visita | 2 | backend | P | T-22 |
| T-25 | Frontend: calendário da agenda | 2 | frontend | G | T-21, T-22 |
| T-26 | Frontend: estados da consulta, paciente rápido e nota da visita | 2 | frontend | M | T-24, T-25 |
| T-27 | Frontend: horário da clínica | 2 | frontend | P | T-23, T-25 |
| T-28 | Seed: consultas e notas | 2 | seed | P | T-18, T-24 |
| T-29 | Frontend: catálogo | 3 | frontend | M | T-09, T-16 |
| T-30 | Orçamentos | 3 | backend | G | T-15, T-16 |
| T-31 | Frontend: editor e lista de orçamentos | 3 | frontend | G | T-21, T-30 |
| T-32 | Frontend: impressão do orçamento | 3 | frontend | P | T-12, T-31 |
| T-33 | Seed: orçamentos | 3 | seed | P | T-18, T-30 |
| T-34 | Pagamentos, estornos e extrato | 4 | backend | G | T-30 |
| T-35 | Relatório de recebimentos | 4 | backend | P | T-34 |
| T-36 | Frontend: pagamentos, saldo e extrato | 4 | frontend | M | T-31, T-34 |
| T-37 | Frontend: relatório de recebimentos | 4 | frontend | P | T-35, T-09 |
| T-38 | Seed: pagamentos | 4 | seed | P | T-33, T-34 |
| T-39 | Testes E2E dos fluxos do MVP | 5 | frontend | M | T-26, T-32, T-36, T-38 |
| T-40 | Revisão de segurança e limites | 5 | backend | M | T-36 |
| T-41 | LGPD: exportação e exclusão dos dados da clínica | 5 | backend | M | T-36 |
| T-42 | Deploy de produção, backup e monitoramento | 5 | infra | G | T-07 |
| T-43 | Documentos legais (termos, privacidade, contrato de operador) | 5 | docs | M | — (humano) |

### Paralelismo possível

```
Onda 0: T-01 ─┬─ T-02 ─┬─ T-03 ── T-04 ──┬─ T-09 (+T-08)
              │        └─ T-06           └─ T-10
              ├─ T-05
              ├─ T-07
              └─ T-08
Onda 1: após T-04 → T-11..T-16 em paralelo (6 agentes); telas T-19..T-21 conforme o backend de cada uma
Onda 2: T-22 e T-23 em paralelo → T-24, T-25 → T-26, T-27
Onda 3: T-29 e T-30 podem começar já na Onda 2 (dependências prontas na Onda 1)
Onda 4: T-34 → T-35, T-36 → T-37
Onda 5: T-42 e T-43 podem começar cedo; T-39..T-41 no fim
```

---

## Onda 0 — Fase 0: esqueleto

### T-01 · Bootstrap do repositório e ferramentas
- **Tipo:** infra · **Tamanho:** M · **Bloqueada por:** —
- **Objetivo:** estrutura de pastas do `AGENTS.md` §4, ferramentas e ambiente
  local.
- **Arquivos:** `api/go.mod` (`github.com/jardelkuhnen/odontoluna/api`, Go
  1.27), `api/Makefile` (`run`, `test`, `lint`, `migrate`, `sqlc`, `seed`),
  `api/sqlc.yaml` (engine postgresql, queries `db/queries`, schema
  `db/migrations`, saída `internal/db`, `pgx/v5`, `emit_json_tags: false`),
  `api/.golangci.yml`, `docker-compose.yml` (postgres:16, mailpit, api, web),
  `.env.example`, `.gitignore`, `.editorconfig`, `README.md` (como rodar).
- **Pronto quando:** `docker compose up -d db mailpit` sobe; `make -C api
  lint` roda sem erro com um `cmd/api/main.go` mínimo.

### T-02 · Núcleo da plataforma
- **Tipo:** backend · **Tamanho:** M · **Bloqueada por:** T-01
- **Objetivo:** tudo que um domínio precisa para expor endpoints.
- **Arquivos:** `api/internal/platform/config/`, `.../database/`
  (pool `pgxpool`, `WithTx`), `.../httpx/` (envelopes `{data}`,
  `{data,meta}`, `{error}`; `WriteJSON`, `WriteError`, erros
  `ErrNotFound`/`ErrConflict`/`ValidationError`; `Bind` com validator e
  mensagens pt-BR; `Pagination` de `page`/`page_size`), `.../logging/`
  (`slog` JSON, middleware de request id e log de acesso),
  `api/internal/server/server.go` e `routes.go` (chi, recover, CORS, timeout,
  `/healthz`, montagem em `/api/v1`), `api/cmd/api/main.go` (desligamento
  gracioso).
- **Contrato:** formato exato dos envelopes e de erro do `AGENTS.md` §8.
- **Pronto quando:** testes de `httpx` (envelopes, 404/409/422/500, paginação
  com limites) passando; `GET /healthz` responde 200 com o banco no ar e 503
  sem ele.

### T-03 · Schema base e utilitários de teste
- **Tipo:** backend · **Tamanho:** M · **Bloqueada por:** T-02
- **Objetivo:** tabelas de clínica e usuário, e a infraestrutura de testes
  de integração.
- **Arquivos:** `api/db/migrations/00001_base.sql`,
  `api/db/queries/clinics.sql`, `api/db/queries/users.sql`,
  `api/internal/platform/testutil/` (`NewDB(t)` com testcontainers e
  migrações aplicadas, isolamento por schema ou banco por teste;
  `NewClinic`, `NewUser`; `TwoClinics(t)` que devolve duas clínicas com um
  usuário de cada papel e tokens prontos — tokens entram na T-04).
- **Contrato:**
  - `clinics`: `id`, `legal_name`, `trade_name`, `document_type`
    (`cnpj`|`cpf`), `document`, `cro_responsible`, `email`, `phone`,
    `zip_code`, `street`, `number`, `complement`, `district`, `city`,
    `state` (UF), `timezone` default `America/Sao_Paulo`, `created_at`,
    `updated_at`.
  - `users`: `id`, `clinic_id`, `name`, `email` (único global, minúsculo),
    `password_hash`, `role` (`admin`|`dentist`|`reception`), `cro`,
    `email_verified_at`, `active` default true, `created_at`, `updated_at`.
  - `refresh_tokens`: `id`, `user_id`, `token_hash`, `expires_at`,
    `revoked_at`, `created_at`.
- **Pronto quando:** `NewDB` sobe o banco uma vez por pacote de teste e
  isola cada teste; exemplo de teste usando `TwoClinics` passando.

### T-04 · Autenticação e papéis
- **Tipo:** backend · **Tamanho:** M · **Bloqueada por:** T-03
- **Objetivo:** login, sessão e controle por papel (`AGENTS.md` §7).
- **Arquivos:** `api/internal/platform/auth/` (JWT HS256 access 15 min;
  refresh opaco 7 dias com hash e rotação; `bcrypt`; middleware
  `Authenticate`; `RequireRole`; `ClinicID(ctx)`, `UserID(ctx)`,
  `Role(ctx)`), `api/internal/users/` só com o necessário para autenticar
  (repository de busca por e-mail), `api/internal/authhttp/` (handlers).
- **Contrato:**
  - `POST /api/v1/auth/login` `{email,password}` → `{data:{access_token,refresh_token,expires_in,user}}`
  - `POST /api/v1/auth/refresh` `{refresh_token}` → mesmo formato (rotaciona)
  - `POST /api/v1/auth/logout` `{refresh_token}` → 204
  - `GET /api/v1/me` → `{data:{user:{id,name,email,role,cro},clinic:{id,trade_name}}}`
  - Usuário inativo ou sem e-mail verificado: 401 com `code` específico.
- **Pronto quando:** testes de login certo/errado, refresh rotacionado
  (antigo deixa de valer), logout, `RequireRole` 403, token de outra clínica
  não acessa nada; `TwoClinics` passa a devolver tokens.

### T-05 · Utilitários Brasil
- **Tipo:** backend · **Tamanho:** P · **Bloqueada por:** T-01
- **Arquivos:** `api/internal/platform/br/` — `cpf.go`, `cnpj.go` (normalizar
  para dígitos, validar dígito verificador), `cep.go`, `phone.go` (+55,
  normalizar), `money.go` (`Cents int64`, soma, percentual com arredondamento
  meio-para-cima), `tz.go` (`America/Sao_Paulo`, início/fim do dia e do mês
  locais em UTC), tags de validação `cpf`, `cnpj`, `cep`, `uf` registradas
  no validator.
- **Pronto quando:** testes de tabela para cada função, incluindo CPFs
  inválidos conhecidos (`111.111.111-11`).

### T-06 · Envio de e-mail
- **Tipo:** backend · **Tamanho:** P · **Bloqueada por:** T-02
- **Arquivos:** `api/internal/platform/mail/` — interface `Sender`
  (`Send(ctx, Message) error`), implementação SMTP, `FakeSender` para testes
  (guarda mensagens), templates HTML + texto com `html/template`
  (`verify_email`, `reset_password`) em pt-BR.
- **Pronto quando:** e-mail de teste chega no mailpit local; teste com
  `FakeSender`.

### T-07 · CI no GitHub Actions
- **Tipo:** infra · **Tamanho:** P · **Bloqueada por:** T-01
- **Arquivos:** `.github/workflows/ci.yml` — jobs `api` (golangci-lint,
  `go test ./...` com Docker para testcontainers, verificação de que `make
  sqlc` não gera diff) e `web` (install, lint, vitest, build). Jobs do `web`
  só rodam se `web/` existir.
- **Pronto quando:** CI verde em um PR de teste; proteção da `main` exige CI.

### T-08 · Bootstrap do frontend e design system
- **Tipo:** frontend · **Tamanho:** G · **Bloqueada por:** T-01
- **Objetivo:** app Nuxt único com o design system do DentalPin.
- **Copiar de DP:** `frontend/nuxt.config.ts` (só o necessário),
  `frontend/app/app.config.ts`, `frontend/app/assets/css/main.css` e
  `typography.css`, `frontend/app/layouts/{default,guest}.vue`,
  `frontend/app/composables/useDensity.ts`, componentes de
  `frontend/app/components/shared/` usados no MVP (`PageHeader`,
  `SectionCard`, `SectionHeader`, `EmptyState`, `StatusBadge`, `Money`,
  `SearchBar`, `FilterBar`, `PaginationBar`, `ListRow`, `DataListLayout`,
  `DataField`, `SegmentedControl`, `DensityToggle`, `DetailPageHeader`,
  `EntityInfoCard`).
- **Adaptar:** remover i18n (textos pt-BR direto), `ModuleSlot`, registro de
  módulos e permissões; componentes vão para `web/app/components/ui/`.
- **Arquivos:** `web/` inteiro (package.json, nuxt.config.ts, eslint,
  vitest, playwright config), `web/app/components/ui/*`,
  `web/app/assets/css/*`, `web/app/layouts/*`, página
  `web/app/pages/_design.vue` (vitrine dos componentes, só em dev).
- **Pronto quando:** `npm run dev`, `lint`, `test` e `build` passam; vitrine
  com todos os componentes nos modos claro e escuro, comparada visualmente
  com o DentalPin.

### T-09 · Frontend: autenticação, `useApi`, layout e menu por papel
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** T-04, T-08
- **Copiar de DP:** `useApi.ts`, `useAuth.ts`, `pages/login.vue`.
- **Arquivos:** `web/app/composables/{useApi,useAuth}.ts` (token, refresh
  automático, erro da API tipado), `web/app/middleware/{auth,role}.global.ts`,
  `web/app/pages/{login,index}.vue`, menu em `layouts/default.vue` com
  `hasRole`, `web/app/utils/format.ts` (`formatMoney`, `formatCPF`,
  `formatCNPJ`, `formatPhone`, `formatCEP`, `formatDate`, `formatDateTime`
  no fuso de São Paulo), `web/app/types/api.ts`.
- **Pronto quando:** login e logout funcionam contra a API; página protegida
  redireciona; vitest para `format.ts` e para o refresh do `useApi`.

### T-10 · CLI: migrate e seed base
- **Tipo:** seed · **Tamanho:** P · **Bloqueada por:** T-04
- **Copiar de DP:** dados da clínica e da equipe pt-BR em
  `backend/app/seeds/demo_data.py`.
- **Arquivos:** `api/cmd/cli/main.go` (`migrate up|down|status`, `seed
  demo`), `api/cmd/cli/seed/seed.go`, `seed_clinic.go`.
- **Contrato:** clínica demo em São Paulo; usuários
  `admin@demo.odontoluna.dev`, `dentista@…`, `recepcao@…`, senha
  `demo1234`, e-mail verificado. Seed idempotente (não duplica se rodar de
  novo).
- **Pronto quando:** `make -C api seed` duas vezes seguidas sem erro; login
  com os três usuários.

---

## Onda 1 — M1: clínica e pacientes

### T-11 · Cadastro SaaS, verificação de e-mail e recuperação de senha
- **Tipo:** backend · **Tamanho:** M · **Bloqueada por:** T-04, T-05, T-06
- **Migração:** 00002 `user_tokens` (`id`, `user_id`, `purpose`
  `verify_email`|`reset_password`, `token_hash`, `expires_at`, `used_at`,
  `created_at`).
- **Arquivos:** `api/internal/signup/` (handler, service, repository, dto,
  routes), `api/db/queries/user_tokens.sql`.
- **Contrato:**
  - `POST /api/v1/auth/signup` `{clinic:{trade_name,document_type,document},admin:{name,email,password}}` → 201; cria clínica + admin na mesma transação e envia e-mail de verificação.
  - `POST /api/v1/auth/verify-email` `{token}` → 204
  - `POST /api/v1/auth/resend-verification` `{email}` → 204 (sempre, sem revelar se existe)
  - `POST /api/v1/auth/forgot-password` `{email}` → 204 (sempre)
  - `POST /api/v1/auth/reset-password` `{token,password}` → 204; revoga refresh tokens do usuário.
- **Regras:** tokens de uso único; verificação vale 48 h, reset 1 h; senha
  mínima de 8 caracteres; e-mail duplicado → 409.
- **Pronto quando:** testes com `FakeSender` cobrindo cadastro, token
  expirado, token reutilizado e reset revogando sessões.

### T-12 · Dados da clínica
- **Tipo:** backend · **Tamanho:** P · **Bloqueada por:** T-04, T-05
- **Arquivos:** `api/internal/clinics/`.
- **Contrato:** `GET /api/v1/clinic` (todos os papéis), `PUT /api/v1/clinic`
  (admin) com os campos de `clinics` da T-03; valida CNPJ/CPF, CEP e UF.
- **Pronto quando:** testes de validação, papel e isolamento.

### T-13 · Equipe (usuários)
- **Tipo:** backend · **Tamanho:** M · **Bloqueada por:** T-04
- **Arquivos:** `api/internal/users/` (amplia o pacote da T-04),
  `api/db/queries/users.sql` (acrescentar queries).
- **Contrato (admin):** `GET /api/v1/users`, `POST /api/v1/users`
  `{name,email,role,cro,password}`, `GET/PUT /api/v1/users/{id}`,
  `POST /api/v1/users/{id}/deactivate`, `POST /api/v1/users/{id}/activate`.
  `GET /api/v1/professionals` (todos os papéis): dentistas ativos, para a
  agenda.
- **Regras:** CRO obrigatório para `dentist`; o admin não desativa a si
  mesmo nem o último admin (409).
- **Pronto quando:** testes das regras, papel e isolamento.

### T-14 · Salas
- **Tipo:** backend · **Tamanho:** P · **Bloqueada por:** T-04
- **Migração:** 00003 `rooms` (`id`, `clinic_id`, `name`, `color`,
  `position`, `archived_at`, timestamps; nome único por clínica entre as
  ativas).
- **Arquivos:** `api/internal/rooms/`, `api/db/queries/rooms.sql`.
- **Contrato:** `GET /api/v1/rooms` (todos), `POST`, `PUT /{id}`,
  `DELETE /{id}` (admin; arquiva).
- **Pronto quando:** testes de CRUD, nome duplicado, papel e isolamento.

### T-15 · Pacientes
- **Tipo:** backend · **Tamanho:** M · **Bloqueada por:** T-04, T-05
- **Referência DP:** `backend/app/modules/patients/` (campos e busca).
- **Migração:** 00004 `patients` (`id`, `clinic_id`, `full_name`,
  `social_name`, `cpf` null, `birth_date`, `sex`, `phone`, `whatsapp`,
  `email`, endereço (mesmos campos da clínica), `notes`, `archived_at`,
  timestamps; CPF único por clínica quando preenchido; índice para busca por
  nome sem acento — `unaccent` + `pg_trgm`).
- **Arquivos:** `api/internal/patients/`, `api/db/queries/patients.sql`.
- **Contrato:** `GET /api/v1/patients?q=&archived=&page=&page_size=` (busca
  por nome, CPF ou telefone), `POST`, `GET /{id}`, `PUT /{id}`,
  `POST /{id}/archive`, `POST /{id}/unarchive`. Todos os papéis.
- **Service exposto para outros domínios:** `Get(ctx, clinicID, id)`,
  `Exists(ctx, clinicID, id)`.
- **Pronto quando:** testes de busca (acento, CPF formatado ou não),
  CPF duplicado 409, arquivamento, isolamento.

### T-16 · Catálogo de procedimentos
- **Tipo:** backend · **Tamanho:** M · **Bloqueada por:** T-04
- **Referência DP:** `backend/app/modules/catalog/` (sem IVA).
- **Migração:** 00012 `procedure_categories` (`id`, `clinic_id`, `name`,
  `position`, `archived_at`, timestamps) e `procedures` (`id`, `clinic_id`,
  `category_id`, `code`, `name`, `description`, `price_cents`,
  `duration_minutes`, `archived_at`, timestamps).
- **Arquivos:** `api/internal/procedures/`,
  `api/db/queries/procedures.sql`,
  `api/internal/procedures/defaults.go` (catálogo padrão portado de DP
  `backend/app/modules/catalog/seed.py`, preços BRL).
- **Contrato:** `GET /api/v1/procedure-categories`, `POST/PUT/DELETE`
  (admin); `GET /api/v1/procedures?q=&category_id=` (todos),
  `POST/PUT/DELETE` (admin). Service: `SeedDefaults(ctx, q, clinicID)`.
- **Pronto quando:** testes de CRUD, preço negativo 422, papel, isolamento e
  `SeedDefaults` idempotente.

### T-17 · Catálogo padrão no cadastro da clínica
- **Tipo:** backend · **Tamanho:** P · **Bloqueada por:** T-11, T-16
- **Arquivos:** `api/internal/signup/service.go` (chamar
  `procedures.SeedDefaults` na transação do cadastro), teste.
- **Pronto quando:** clínica recém-cadastrada já tem catálogo.

### T-18 · Seed: pacientes e catálogo
- **Tipo:** seed · **Tamanho:** P · **Bloqueada por:** T-10, T-15, T-16
- **Copiar de DP:** pacientes pt-BR de `backend/app/seeds/demo_data.py`.
- **Arquivos:** `api/cmd/cli/seed/seed_patients.go`, `seed_catalog.go`.
- **Pronto quando:** ~15 pacientes com CPF válido gerado, CEP e +55; catálogo
  padrão carregado; idempotente.

### T-19 · Frontend: cadastro, verificação e senha
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** T-09, T-11
- **Copiar de DP:** `frontend/app/pages/setup.vue` (base visual),
  layout `guest`.
- **Arquivos:** `web/app/pages/{signup,verify-email,forgot-password,reset-password}.vue`.
- **Pronto quando:** fluxo completo com mailpit local; erros de validação
  exibidos por campo.

### T-20 · Frontend: clínica, equipe e salas
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** T-09, T-12, T-13, T-14
- **Copiar de DP:** `frontend/app/pages/settings/**`,
  `frontend/app/components/settings/**`, `useUsers.ts`.
- **Arquivos:** `web/app/pages/settings/{index,clinic,team,rooms}.vue`,
  `web/app/components/settings/*`, `web/app/composables/{useClinic,useUsers,useRooms}.ts`.
- **Pronto quando:** admin edita a clínica, gerencia equipe e salas; outros
  papéis não veem o menu.

### T-21 · Frontend: pacientes
- **Tipo:** frontend · **Tamanho:** G · **Bloqueada por:** T-09, T-15
- **Copiar de DP:** `backend/app/modules/patients/frontend/pages/patients/{index,[id]}.vue`,
  `components/patient/{PatientStickyHeader,QuickActionsCard,PatientSectionEditModal}.vue`,
  `components/patient/info/{PersonalInfoCard,ContactInfoCard,CopyableField}.vue`,
  `frontend/app/components/shared/PatientSearch.vue`.
- **Adaptar:** campos Brasil (CPF, nome social, WhatsApp, CEP), remover abas
  e slots de módulos ausentes; a ficha tem espaço para "Próxima consulta",
  "Orçamentos" e "Pagamentos" preenchido nas ondas seguintes.
- **Arquivos:** `web/app/pages/patients/{index,[id]}.vue`,
  `web/app/components/patients/*`, `web/app/composables/usePatients.ts`,
  `web/app/components/ui/PatientSearch.vue` (novo em `ui/`, reutilizado pela
  agenda).
- **Pronto quando:** listar, buscar, criar, editar, arquivar e reativar;
  comparação visual com DP.

---

## Onda 2 — M2: agenda

### T-22 · Agenda: consultas
- **Tipo:** backend · **Tamanho:** G · **Bloqueada por:** T-14, T-15
- **Referência DP:** `backend/app/modules/agenda/` (estados, conflitos).
- **Migração:** 00006 `appointments` (`id`, `clinic_id`, `patient_id`,
  `dentist_id` → users, `room_id`, `starts_at`, `ends_at`, `status`
  (`scheduled`, `confirmed`, `checked_in`, `in_treatment`, `completed`,
  `cancelled`, `no_show`), `status_changed_at`, `reason`,
  `cancellation_reason`, timestamps; `check (ends_at > starts_at)`; índice
  `(clinic_id, starts_at)`).
- **Arquivos:** `api/internal/appointments/`,
  `api/db/queries/appointments.sql`.
- **Contrato:**
  - `GET /api/v1/appointments?from=&to=&room_id=&dentist_id=&patient_id=` (sem paginação; intervalo máximo 31 dias)
  - `POST /api/v1/appointments`, `GET/PUT /{id}` (mover/redimensionar = `PUT` com novos horários/sala/dentista)
  - `POST /{id}/status` `{status, reason?}`
  - `GET /api/v1/patients/{id}/appointments?scope=upcoming|past`
- **Regras:** transições permitidas `scheduled→confirmed|cancelled|no_show|checked_in`,
  `confirmed→checked_in|cancelled|no_show`, `checked_in→in_treatment|cancelled`,
  `in_treatment→completed`; outras → 409. Conflito de horário (mesma sala ou
  mesmo dentista, ignorando canceladas) → 409 com a consulta conflitante.
  Dentista precisa ter papel `dentist` e estar ativo.
- **Pronto quando:** testes de transições, conflitos, intervalo, papel e
  isolamento (incluindo `patient_id` e `room_id` de outra clínica → 422).

### T-23 · Horário de funcionamento da clínica
- **Tipo:** backend · **Tamanho:** P · **Bloqueada por:** T-04
- **Migração:** 00007 `clinic_hours` (`id`, `clinic_id`, `weekday` 0–6,
  `opens_at` time, `closes_at` time; várias faixas por dia).
- **Arquivos:** `api/internal/clinichours/`,
  `api/db/queries/clinic_hours.sql`.
- **Contrato:** `GET /api/v1/clinic/hours` (todos), `PUT /api/v1/clinic/hours`
  (admin; substitui a semana inteira).
- **Regras:** faixas do mesmo dia não se sobrepõem; fora do horário a agenda
  **avisa**, não bloqueia.
- **Pronto quando:** testes de sobreposição, papel e isolamento.

### T-24 · Nota da visita
- **Tipo:** backend · **Tamanho:** P · **Bloqueada por:** T-22
- **Migração:** 00008 `visit_notes` (`id`, `clinic_id`, `appointment_id`
  único, `author_id`, `body`, timestamps).
- **Arquivos:** `api/internal/visitnotes/`, `api/db/queries/visit_notes.sql`.
- **Contrato:** `GET/PUT /api/v1/appointments/{id}/note` (admin, dentist);
  `GET /api/v1/patients/{id}/notes` (admin, dentist).
- **Pronto quando:** testes de papel (recepção 403) e isolamento.

### T-25 · Frontend: calendário da agenda
- **Tipo:** frontend · **Tamanho:** G · **Bloqueada por:** T-21, T-22
- **Copiar de DP:** `backend/app/modules/agenda/frontend/pages/appointments/index.vue`,
  `components/clinical/{AppointmentCalendar,AppointmentDailyView,AppointmentCard,AppointmentModal,ProfessionalsStrip,AppointmentsMode}.vue`.
- **Adaptar:** visões semanal e diária (kanban e móvel ficam para depois),
  arrastar para mover e redimensionar, filtro por sala e dentista.
- **Arquivos:** `web/app/pages/agenda.vue`, `web/app/components/agenda/*`,
  `web/app/composables/useAppointments.ts`.
- **Pronto quando:** criar, mover, redimensionar e cancelar; conflito 409
  exibido de forma clara; comparação visual com DP.

### T-26 · Frontend: estados da consulta, paciente rápido e nota da visita
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** T-24, T-25
- **Copiar de DP:** `components/clinical/AppointmentQuickActions.vue`,
  `frontend/app/composables/useEntityStatus.ts`.
- **Arquivos:** `web/app/components/agenda/{AppointmentStatusActions,QuickPatientForm,VisitNotePanel}.vue`,
  "Próxima consulta" e "Notas" na ficha do paciente
  (`web/app/components/patients/`).
- **Pronto quando:** fluxo agendada → concluída pela agenda; paciente novo
  criado dentro do modal de consulta; nota salva e visível na ficha.

### T-27 · Frontend: horário da clínica
- **Tipo:** frontend · **Tamanho:** P · **Bloqueada por:** T-23, T-25
- **Copiar de DP:** `backend/app/modules/schedules/frontend/components/WeeklyShiftGrid.vue`.
- **Arquivos:** `web/app/pages/settings/hours.vue`, sombreamento de "fora do
  horário" no calendário.
- **Pronto quando:** admin edita a semana; agenda mostra fora do horário e
  avisa ao marcar nele.

### T-28 · Seed: consultas e notas
- **Tipo:** seed · **Tamanho:** P · **Bloqueada por:** T-18, T-24
- **Copiar de DP:** consultas de `demo_data.py` (horários pt-BR 08–12,
  13–18), relativas à data de hoje.
- **Arquivos:** `api/cmd/cli/seed/seed_appointments.go`.
- **Pronto quando:** semana atual com consultas em vários estados, sem
  conflitos; horário da clínica preenchido.

---

## Onda 3 — M3: catálogo e orçamentos

### T-29 · Frontend: catálogo
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** T-09, T-16
- **Copiar de DP:** `backend/app/modules/catalog/frontend/**`.
- **Arquivos:** `web/app/pages/settings/procedures.vue`,
  `web/app/components/procedures/*`, `web/app/composables/useProcedures.ts`.
- **Pronto quando:** admin gerencia categorias e procedimentos; demais papéis
  só leem.

### T-30 · Orçamentos
- **Tipo:** backend · **Tamanho:** G · **Bloqueada por:** T-15, T-16
- **Referência DP:** `backend/app/modules/budget/` (cálculo de totais).
- **Migração:** 00009 `quotes` (`id`, `clinic_id`, `patient_id`,
  `dentist_id`, `number` sequencial por clínica, `status` (`draft`,
  `presented`, `accepted`, `rejected`), `discount_cents`, `subtotal_cents`,
  `total_cents`, `valid_until`, `notes`, `presented_at`, `decided_at`,
  `rejection_reason`, timestamps) e `quote_items` (`id`, `clinic_id`,
  `quote_id`, `procedure_id`, `description`, `tooth` (FDI, texto),
  `quantity`, `unit_price_cents`, `discount_cents`, `total_cents`,
  `position`).
- **Arquivos:** `api/internal/quotes/`, `api/db/queries/quotes.sql`.
- **Contrato:** `GET /api/v1/quotes?patient_id=&status=`, `POST`,
  `GET /{id}` (com itens), `PUT /{id}` (só `draft`; substitui itens),
  `POST /{id}/present`, `POST /{id}/accept`, `POST /{id}/reject`
  `{reason}`, `POST /{id}/reopen` (volta `presented`/`rejected` para
  `draft`). Leitura: todos; escrita: admin e dentist.
- **Regras:** totais calculados no service (nunca aceitos do cliente);
  preço copiado do catálogo no momento da inclusão; desconto não passa do
  subtotal; orçamento aceito é imutável.
- **Service exposto:** `Get(ctx, clinicID, id)` (usado por pagamentos). O
  saldo não fica no orçamento; é calculado a partir dos pagamentos (T-34).
- **Pronto quando:** testes de totais (arredondamento), transições, edição
  bloqueada fora de `draft`, numeração concorrente sem duplicar, papel e
  isolamento.

### T-31 · Frontend: editor e lista de orçamentos
- **Tipo:** frontend · **Tamanho:** G · **Bloqueada por:** T-21, T-30
- **Copiar de DP:** `backend/app/modules/budget/frontend/pages/budgets/**`,
  `components/budget/{BudgetItemModal,BudgetStatusBadge,BudgetFilters}.vue`,
  `frontend/app/components/shared/{EntityTotalsCard,EntityActionBar,EntityStatusChips}.vue`.
- **Arquivos:** `web/app/pages/quotes/{index,[id]}.vue`,
  `web/app/components/quotes/*`, `web/app/composables/useQuotes.ts`,
  aba "Orçamentos" na ficha do paciente.
- **Pronto quando:** criar a partir da ficha, adicionar itens do catálogo com
  dente, desconto, apresentar, aceitar e recusar; comparação visual com DP.

### T-32 · Frontend: impressão do orçamento
- **Tipo:** frontend · **Tamanho:** P · **Bloqueada por:** T-12, T-31
- **Arquivos:** `web/app/pages/quotes/[id]/print.vue` (layout sem menu,
  `@media print`, cabeçalho com dados da clínica, itens, totais, validade,
  espaço para assinatura).
- **Pronto quando:** impressão em A4 legível pelo navegador.

### T-33 · Seed: orçamentos
- **Tipo:** seed · **Tamanho:** P · **Bloqueada por:** T-18, T-30
- **Copiar de DP:** orçamentos de `demo_data.py`.
- **Arquivos:** `api/cmd/cli/seed/seed_quotes.go`.
- **Pronto quando:** ~10 orçamentos em todos os estados.

---

## Onda 4 — M4: pagamentos

### T-34 · Pagamentos, estornos e extrato
- **Tipo:** backend · **Tamanho:** G · **Bloqueada por:** T-30
- **Referência DP:** `backend/app/modules/payments/` (simplificado: um
  pagamento → um orçamento).
- **Migração:** 00010 `payments` (`id`, `clinic_id`, `patient_id`,
  `quote_id`, `kind` (`payment`|`refund`), `method` (`pix`, `cash`,
  `debit_card`, `credit_card`, `boleto`, `bank_transfer`),
  `installments` (só crédito), `amount_cents` (> 0), `paid_at` (data),
  `refund_of_id` null, `reason`, `created_by`, `created_at`).
- **Arquivos:** `api/internal/payments/`, `api/db/queries/payments.sql`.
- **Contrato:**
  - `POST /api/v1/payments` `{quote_id,method,installments?,amount_cents,paid_at}`
  - `POST /api/v1/payments/{id}/refund` `{amount_cents,reason}`
  - `GET /api/v1/quotes/{id}/balance` → `{total_cents,paid_cents,refunded_cents,due_cents}`
  - `GET /api/v1/patients/{id}/statement` → pagamentos, estornos e saldo por orçamento
  - Escrita: admin e reception; leitura: todos.
- **Regras:** só orçamento `accepted` recebe pagamento; pagamento acima do
  saldo devedor → 422; estorno até o valor pago daquele pagamento (soma dos
  estornos); registros nunca são editados nem apagados.
- **Pronto quando:** testes de saldo, pagamento a maior, estornos parciais
  múltiplos, concorrência (dois pagamentos simultâneos não ultrapassam o
  total), papel e isolamento.

### T-35 · Relatório de recebimentos
- **Tipo:** backend · **Tamanho:** P · **Bloqueada por:** T-34
- **Arquivos:** `api/internal/reports/`, `api/db/queries/reports.sql`.
- **Contrato:** `GET /api/v1/reports/received?from=&to=` (admin) →
  total líquido e por forma de pagamento, por dia, no fuso da clínica.
- **Pronto quando:** testes de agregação com estornos e virada de dia no fuso.

### T-36 · Frontend: pagamentos, saldo e extrato
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** T-31, T-34
- **Copiar de DP:** `backend/app/modules/payments/frontend/components/{PaymentCreateModal,RefundConfirmModal,BudgetPaymentsCard,PatientPaymentsPanel}.vue`.
- **Arquivos:** `web/app/components/payments/*`,
  `web/app/composables/usePayments.ts`, cartão de saldo no orçamento, aba
  "Pagamentos" na ficha do paciente.
- **Pronto quando:** registrar pagamento (com parcelas no crédito), estornar e
  ver o extrato; comparação visual com DP.

### T-37 · Frontend: relatório de recebimentos
- **Tipo:** frontend · **Tamanho:** P · **Bloqueada por:** T-09, T-35
- **Copiar de DP:** `backend/app/modules/payments/frontend/pages/reports/**`
  (só o necessário).
- **Arquivos:** `web/app/pages/reports/received.vue`.
- **Pronto quando:** admin escolhe o período e vê total e divisão por forma.

### T-38 · Seed: pagamentos
- **Tipo:** seed · **Tamanho:** P · **Bloqueada por:** T-33, T-34
- **Arquivos:** `api/cmd/cli/seed/seed_payments.go`.
- **Pronto quando:** orçamentos aceitos com pagamentos parciais e totais,
  formas variadas e um estorno.

---

## Onda 5 — Lançamento

### T-39 · Testes E2E dos fluxos do MVP
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** T-26, T-32, T-36, T-38
- **Arquivos:** `web/tests/e2e/*.spec.ts`, job de E2E no CI.
- **Fluxos:** cadastro da clínica → login; recepção cadastra paciente e marca
  consulta; dentista atende e escreve nota; dentista faz orçamento e paciente
  aceita; recepção registra pagamento; admin vê o relatório.
- **Pronto quando:** fluxos verdes no CI com o seed de demo.

### T-40 · Revisão de segurança e limites
- **Tipo:** backend · **Tamanho:** M · **Bloqueada por:** T-36
- **Arquivos:** `api/internal/platform/ratelimit/`, ajustes em `server/`.
- **Escopo:** limite de tentativas em login, cadastro e esqueci-senha;
  cabeçalhos de segurança; CORS restrito ao domínio do app; revisão de todas
  as queries (`clinic_id` em todas) com relatório em `docs/adr/` se houver
  exceção; logs sem CPF, e-mail ou telefone.
- **Pronto quando:** testes de rate limit; checklist da revisão anexado à
  issue.

### T-41 · LGPD: exportação e exclusão dos dados da clínica
- **Tipo:** backend · **Tamanho:** M · **Bloqueada por:** T-36
- **Arquivos:** `api/internal/account/`, página
  `web/app/pages/settings/account.vue`.
- **Contrato:** `POST /api/v1/account/export` (admin) → ZIP com CSV de cada
  tabela da clínica, enviado por e-mail com link temporário;
  `POST /api/v1/account/close` (admin, com confirmação de senha) → agenda a
  exclusão definitiva após 30 dias.
- **Pronto quando:** testes da exportação (só dados da clínica) e do
  encerramento.

### T-42 · Deploy de produção, backup e monitoramento
- **Tipo:** infra · **Tamanho:** G · **Bloqueada por:** T-07
- **Decisão pendente:** provedor de hospedagem (registrar em ADR antes de
  começar).
- **Escopo:** `Dockerfile` de produção da api e do web, deploy automático da
  `main`, PostgreSQL gerenciado, backup diário com teste de restauração
  documentado em `docs/runbooks/`, captura de erros e verificação de
  disponibilidade, domínio e HTTPS.
- **Pronto quando:** ambiente de homologação no ar com o seed de demo;
  restauração testada.

### T-43 · Documentos legais
- **Tipo:** docs · **Tamanho:** M · **Bloqueada por:** — · **Responsável:**
  humano (com jurídico)
- **Escopo:** termos de uso, política de privacidade, contrato de operador
  de dados (LGPD); resolver a licença do DentalPin (RFC 0001 §2.1).
- **Pronto quando:** textos aprovados e publicados nas páginas do app.
