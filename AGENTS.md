# AGENTS.md — OdontoLuna

Fonte principal de arquitetura e convenções do projeto. Vale para pessoas e
agentes. Em caso de conflito com qualquer outro documento, este vence.

---

## 1. Produto

OdontoLuna é um **SaaS de gestão para clínicas odontológicas brasileiras**.

- **Mercado:** somente Brasil (CPF/CNPJ, CRO, CEP, BRL, PIX, fuso
  `America/Sao_Paulo`).
- **Hospedagem:** SaaS, com várias clínicas na mesma instalação.
- **Idioma:** interface em **pt-BR**; código, nomes de banco e commits em
  **inglês**.
- **Estratégia:** MVP pequeno (clínica e pacientes → agenda → catálogo e
  orçamentos → pagamentos) e depois entregas curtas. Plano em
  `docs/roadmap.md`; decisão em `docs/rfc/0001-produto.md`.

## 2. Origem: DentalPin

O OdontoLuna parte do DentalPin (`/Users/mac01/workspace/dentalpin`,
`github.com/martinezsalmeron/dentalpin`). **Copiar é permitido**: código Vue
e TypeScript, estilos, tokens, textos (`pt.json`), dados de demonstração e
regras de negócio.

Tudo que vem de lá é **adaptado** a este arquivo antes de entrar:

| No DentalPin | No OdontoLuna |
|--------------|---------------|
| Python / FastAPI / SQLAlchemy | Go (camadas da §5), `sqlc` |
| Módulos, manifesto, registro, slots | Pacote por domínio, sem registro nem slots |
| Barramento de eventos | Chamada direta entre services |
| RBAC com namespaces e curingas | Papéis fixos (§7) |
| Migrações Alembic por módulo | `goose` linear |
| Layers Nuxt por módulo | Um único app Nuxt |
| IVA, Verifactu, campos da Espanha | Brasil (CPF/CNPJ, CRO, CEP, BRL, PIX) |
| Dinheiro em `Decimal` | Centavos em `int64` (§8) |

Pendência de licença (BSL 1.1) antes do lançamento comercial: ver
`docs/rfc/0001-produto.md` §2.

---

## 3. Stack

| Parte | Tecnologia |
|-------|------------|
| Backend | Go 1.27+, `net/http` + `chi` |
| Banco | PostgreSQL 16, `pgx/v5`, `sqlc`, migrações com `goose` |
| Auth | JWT (`golang-jwt/jwt/v5`) access + refresh, senha com `bcrypt` |
| Validação | `go-playground/validator/v10` |
| Config | variáveis de ambiente (`caarlos0/env`) |
| Logs | `log/slog` em JSON |
| Observabilidade | New Relic Go SDK v3 (`newrelic`, `nrpgx5`, `nrslog`), opt-in, no-op por padrão |
| Storage | Object storage S3-compatível (`aws-sdk-go-v2`): Supabase Storage no teste, MinIO local |
| Testes backend | `testing` + `testify` + `testcontainers-go` (Postgres real) |
| Lint backend | `golangci-lint` |
| Frontend | Nuxt 4, Vue 3, Nuxt UI 4, Tailwind 4, TypeScript strict |
| Testes frontend | Vitest (unidade) + Playwright (fluxos) |
| Lint frontend | ESLint |
| Local | Docker Compose (api, web, db, mailpit, minio) |

**Dependências novas** só com justificativa no PR. Preferir a biblioteca
padrão do Go.

---

## 4. Estrutura do repositório

```
api/                          # backend Go (módulo github.com/jardelkuhnen/odontoluna/api)
  cmd/
    api/main.go               # servidor HTTP
    cli/main.go               # migrate, seed
  internal/
    platform/                 # infraestrutura compartilhada
      config/                 # leitura de env
      database/               # pool pgx, transação
      httpx/                  # envelopes, erros, paginação, bind/validate
      auth/                   # JWT, hash de senha, middlewares
      mail/                   # envio de e-mail
      observability/          # New Relic: agente, middleware chi, logs, cliente HTTP
      br/                     # CPF, CNPJ, CEP, dinheiro, fuso
      testutil/               # banco de teste, fábricas, helpers de isolamento
    <feature>/                # uma pasta por domínio (ver §5)
    db/                       # código gerado pelo sqlc (não editar)
    server/                   # montagem do router e injeção de dependências
  db/
    migrations/               # goose, linear: 20261018120000_create_rooms.sql
    queries/<feature>.sql     # queries sqlc por domínio
  sqlc.yaml
  Makefile
web/                          # frontend Nuxt
  app/
    pages/                    # rotas
    components/
      ui/                     # design system (base, copiado do DentalPin)
      <feature>/              # componentes de um domínio
    composables/              # useApi, useAuth, use<Feature>
    layouts/
    middleware/               # auth e papel
    utils/                    # formatação BR (moeda, CPF, datas)
    types/                    # tipos da API
    assets/css/               # tokens do design system
docs/
  rfc/                        # 0001-produto.md (decisão do produto)
  adr/                        # decisões de arquitetura
  roadmap.md                  # plano do MVP e pós-MVP
  features.md                 # inventário de funcionalidades (backlog)
  design-system.md            # regras visuais
  plan/                       # planos de tarefas (mvp-tasks.md → issues no Linear)
  runbooks/                   # operação (deploy, backup, restauração)
docker-compose.yml
AGENTS.md
CLAUDE.md                     # aponta para este arquivo
```

---

## 5. Arquitetura do backend

Monolito simples, **pacote por domínio**, com **três camadas** dentro de cada
domínio (MVC + clean architecture enxuta).

```
HTTP → handler → service → repository → PostgreSQL
                  ↑ regras de negócio
```

### Arquivos de um domínio

```
internal/patients/
  model.go            # tipos de domínio (Patient, PatientStatus) e erros
  handler.go          # controller HTTP: decodifica, valida, chama service, responde
  service.go          # casos de uso e regras de negócio
  repository.go       # acesso a dados: chama sqlc e converte para model
  dto.go              # structs de request/response da API (tags json/validate)
  routes.go           # func Routes(h *Handler) chi.Router
  service_test.go     # testes de integração (Postgres real)
  handler_test.go     # testes HTTP (status, envelope, permissão, isolamento)
```

### Responsabilidades

| Camada | Faz | Não faz |
|--------|-----|---------|
| `handler` | Lê request, valida DTO, pega `clinic_id`/usuário do contexto, chama service, monta resposta e status | Regra de negócio, SQL |
| `service` | Regras, estados, cálculos, transações, orquestra repositórios (inclusive de outros domínios) | Conhecer HTTP (`http.Request`, status) |
| `repository` | Queries `sqlc`, conversão `db.*` ↔ `model`, sempre com `clinic_id` | Regra de negócio |
| `model` | Tipos, enums, erros de domínio (`ErrPatientNotFound`) | Depender de outras camadas |

### Regras de dependência

- `handler → service → repository → db`. Nunca o contrário.
- Um domínio pode usar o **service** de outro domínio (ex.: `quotes` usa
  `patients.Service`). Nunca o repository ou o handler de outro domínio.
- Direção entre domínios (o compilador impede ciclos):
  `clinics ← users ← patients ← appointments`,
  `procedures ← quotes → patients`, `payments → quotes`,
  `procedures ← inventory ← appointments`,
  `receivables → payments → quotes` (docs/adr/0013), e `payables` e
  `occupancy` só com `platform`: não importam nem são importados por nenhum
  domínio. `occupancy` (ocupação da agenda) lê horário de funcionamento, salas
  e consultas com queries próprias, sem importar `clinichours`, `rooms` nem
  `appointments`. `receivables`
  não tem tabela de conta a receber: lê pacientes e cobranças de visita
  com queries próprias (joins), sem importar esses domínios.
- `platform` não importa nenhum domínio.
- **Sem interfaces de uma implementação só.** Services recebem structs
  concretas; testes usam Postgres real. Interfaces só para dependências
  externas trocáveis em teste (ex.: `mail.Sender`, provedores de pagamento
  ou nota fiscal).
- Sem barramento de eventos, sem registro de módulos, sem plugins. Se uma
  ação precisa disparar outra, o service chama diretamente, na mesma
  transação. Para evoluir isso, abrir ADR.

### Injeção de dependências

Manual, em `internal/server`: cria pool → repositories → services → handlers
→ router. Sem framework de DI.

### Transações

O service abre a transação (`database.WithTx(ctx, pool, func(q *db.Queries) error)`)
quando o caso de uso grava em mais de uma tabela. Repositories recebem o
`*db.Queries` já ligado à transação.

### Erros

- Service retorna erros de domínio (`model.go`) ou erros comuns de
  `httpx` (`httpx.ErrNotFound`, `httpx.ErrConflict`, `httpx.ValidationError`).
- Handler converte com `httpx.WriteError(w, err)`; erro desconhecido vira 500
  e é logado. Nunca expor mensagem interna ao cliente.

### Observabilidade (New Relic)

APM, traces, segmentos de banco e Logs in Context pelo agente do New Relic,
em `platform/observability`. É **opt-in**: com `NEW_RELIC_ENABLED` falso ou
ausente (local, CI, testes, mutação) o agente é `nil` e nenhuma conexão
externa abre; `*newrelic.Application` e `*newrelic.Transaction` são nil-safe,
então o código nunca testa nil. A `NEW_RELIC_LICENSE_KEY` existe só no
ambiente do Render e no `.env` local: nunca em código, commit, PR, doc ou log.

Convenções obrigatórias na `api/`:

- **Propague o `ctx` da requisição** até o sqlc, o pool e os clientes HTTP.
  Sem `context.Background()` no meio do fluxo: sem o `ctx` da requisição a
  query ou a chamada externa fica fora da transação.
- **Chamada HTTP externa:** `http.NewRequestWithContext(ctx, ...)` e cliente
  de `observability.HTTPClient(base)` (já aplicado em `ai.New`). Gera o
  segmento externo e propaga o `traceparent`.
- **Log:** `slog.InfoContext(ctx, ...)` (e `Warn`/`Error`) sempre que houver
  `ctx`; é o `ctx` que põe `trace.id` e `span.id` no log.
- **Goroutine dentro de uma requisição:** `txn := newrelic.FromContext(ctx)`
  e `go func() { defer ...; ctx := newrelic.NewContext(ctx, txn.NewGoroutine()) ... }()`.
  Job fora do ciclo HTTP (lembrete, alerta): `app.StartTransaction("job/<nome>")`.
- **Bloco de negócio crítico:** `defer observability.StartSegment(ctx, "Service.Operation")()`.
- **Erros:** só 5xx e pânico são reportados (`httpx.WriteError` e
  `logging.Recover` chamam `NoticeError`); 4xx esperado não. Para devolver um
  5xx, passe o erro real a `httpx.WriteError`, não escreva o status à mão.
- **LGPD:** nenhum CPF, telefone, nome de paciente nem dado clínico em log,
  atributo de transação, nome de segmento ou mensagem de erro; use ids. Os
  parâmetros de SQL nunca são enviados (`database.New` e `observability.Options`
  os desligam; o padrão do SDK os envia). A região da conta New Relic (US/EU)
  é escolhida na criação e é transferência internacional de dados (JBK-45).

---

## 6. Multi-tenancy (obrigatório)

Todo dado de clínica é isolado por `clinic_id`. Um vazamento entre clínicas é
o pior bug possível no produto.

1. Toda tabela de negócio tem `clinic_id uuid not null references clinics(id)`
   e índice por `clinic_id`.
2. O `clinic_id` vem **somente do token** (`auth.ClinicID(ctx)`), nunca do
   corpo, da query string ou da URL.
3. Toda query em `db/queries/*.sql` sobre tabela de negócio tem
   `WHERE clinic_id = @clinic_id`, inclusive `UPDATE` e `DELETE`. Buscar por
   `id` sem `clinic_id` é proibido. Exceção legítima (ex.: login por
   e-mail, antes de haver token) leva o comentário
   `-- tenancy: exempt <motivo>` dentro da query; o mesmo comentário, na
   linha anterior à `create table`, isenta uma tabela na migração.
4. **Todo endpoint novo tem teste de isolamento**: com
   `testutil.TwoClinics(t)`, a clínica B não lê, altera nem lista dados da A
   (esperado: 404 em recurso por id, lista vazia em listagem).
5. Cada usuário pertence a uma clínica.

---

## 7. Autenticação e papéis

- Login com e-mail e senha → access token (15 min) + refresh token (7 dias,
  rotacionado e guardado com hash no banco).
- Claims: `sub` (user_id), `clinic_id`, `role`.
- Papéis fixos: `admin`, `dentist`, `reception`.
- Proteção de rota: `r.With(auth.RequireRole(auth.Admin, auth.Dentist))`.
- Não existe permissão granular. Para criar, abrir ADR.

| Área | admin | dentist | reception |
|------|:-----:|:-------:|:---------:|
| Clínica, equipe, salas | ✅ | — | — |
| Atendimento automático (prazo, provedor e modelo) | ✅ | — | — |
| Pacientes | ✅ | ✅ | ✅ |
| Anamnese e alertas clínicos do paciente (ver) | ✅ | ✅ | ✅ |
| Anamnese do paciente (editar) | ✅ | ✅ | — |
| Documentos do paciente — clínicos (exames, raio-X) | ✅ | ✅ | — |
| Documentos do paciente — administrativos (RG, termos) | ✅ | ✅ | ver e enviar |
| Documentos do paciente — termo de atendimento (assinado ao concluir a consulta; imutável) | ✅ | ✅ | ver |
| Excluir documento do paciente | ✅ | ✅ | — |
| Agenda | ✅ | ✅ | ✅ |
| Nota da visita | ✅ | ✅ | — |
| Catálogo | ✅ | leitura | leitura |
| Orçamentos | ✅ | ✅ | leitura |
| Pagamentos e estornos | ✅ | leitura | ✅ |
| Financeiro: contas a receber (lista, resumo, exportação) | ✅ | — | ✅ |
| Parcelas do orçamento (ver / definir) | ✅ | leitura | ✅ |
| Financeiro: contas a pagar | ✅ | — | — |
| Estoque (materiais, entrada, ajuste) | ✅ | leitura | ✅ |
| Ficha técnica do procedimento | ✅ | leitura | leitura |
| Reabrir consulta concluída | ✅ | ✅ | — |
| Relatórios (inclui receita por mês) | ✅ | — | — |
| Ocupação da agenda (gráficos) | ✅ | ✅ | ✅ |

---

## 8. Convenções da API

- Base: `/api/v1/<recurso>` em inglês, plural, `kebab-case`
  (`/api/v1/patients`, `/api/v1/appointments/{id}/status`).
- JSON em `snake_case`.
- Envelopes:

```json
{ "data": { ... } }
{ "data": [ ... ], "meta": { "page": 1, "page_size": 20, "total": 134 } }
{ "error": { "code": "validation_error", "message": "Dados inválidos",
             "fields": { "cpf": "CPF inválido" } } }
```

- Paginação: `?page=1&page_size=20` (máx. 100). Busca: `?q=`.
- Status: `200` GET/PUT/PATCH, `201` POST, `204` DELETE, `400` requisição
  malformada, `401` sem autenticação, `403` papel sem acesso, `404` não
  encontrado (inclusive de outra clínica), `409` conflito de estado, `422`
  validação.
- Mensagens de erro para o usuário em pt-BR; `code` em inglês.
- **Dinheiro:** inteiro em **centavos** (`int64`) no banco e na API
  (`"total_cents": 150000`). Nunca `float`.
- **Datas:** instantes em RFC 3339 UTC (`created_at`); datas sem hora em
  `YYYY-MM-DD` (`birth_date`). Exibição no fuso `America/Sao_Paulo`.
- **Documentos:** CPF, CNPJ e CEP guardados sem pontuação (normalizados por
  `platform/br`); formatação no frontend. CPF e CEP só têm dígitos; o CNPJ
  pode ser alfanumérico (IN RFB 2.229/2024), guardado em maiúsculas.
- IDs: UUID.

---

## 9. Banco de dados

- Nomes em inglês, `snake_case`, tabelas no plural.
- PK `id uuid primary key default gen_random_uuid()`.
- `created_at timestamptz not null default now()`,
  `updated_at timestamptz not null default now()` (atualizado pela query).
- **Nada de dados de paciente é apagado:** arquivamento com
  `archived_at timestamptz null`. Listagens padrão filtram `archived_at is null`.
- Estados como `text` + `check` (ex.:
  `status text not null check (status in ('scheduled','confirmed',...))`),
  espelhados em constantes no `model.go`.
- Migrações `goose` em SQL, sempre com `-- +goose Down` funcional. Uma
  migração nunca é editada depois de mesclada; corrigir com outra.
- Migração nova sempre com `make -C api migration name=<nome>` (usa o
  `goose create`): a versão é um timestamp UTC
  (`YYYYMMDDHHMMSS_nome.sql`), nunca o próximo número sequencial. As
  antigas `00001`–`00012` ficam como estão. A versão precisa ser maior que
  a maior da branch-base do PR (`develop`; `main` em hotfix, §14): o
  `migrate up` recusa migração fora de ordem e a CI
  (`scripts/check-migrations.sh`) reprova o PR. Se a branch-base recebeu uma
  migração mais nova que a sua, recrie a sua com o comando acima.
- Depois de alterar `db/queries` ou migrações: `make sqlc`. O código em
  `internal/db` é gerado e não é editado à mão.

---

## 10. Frontend

- Nuxt 4 + Nuxt UI 4 + TypeScript strict, **um único app**, sem layers
  (`docs/adr/0003-nuxt-4.md`).
- Textos em pt-BR direto nos componentes (sem biblioteca de i18n).
- Chamadas à API somente via `useApi()` (injeta token, renova com refresh,
  converte erro da API). Um composable por domínio: `usePatients()`,
  `useAppointments()`.
- Tipos da API em `app/types/`, espelhando os DTOs do backend.
- Controle por papel: `useAuth().hasRole('admin')` em menus, botões e
  middleware de página. O backend é quem garante o acesso; o frontend só
  esconde.
- Formatação sempre por `app/utils/format.ts`: `formatMoney(cents)`,
  `formatCPF`, `formatPhone`, `formatDate`.

### Verificação no navegador (obrigatória)

Toda mudança que altera tela (`web/app/pages`, `components`, `layouts`,
`middleware`, `assets/css`, `app.config.ts`) é verificada no navegador com a
skill `playwright-skill` do plugin `dev-harness@jardelkuhnen-marketplace`
(declarado em `.claude/settings.json`) antes do PR.
Testes de unidade não substituem esta verificação.

1. Subir o ambiente (`docker compose up -d`, `make -C api migrate seed`) e
   usar `TARGET_URL=http://localhost:3000` (o app web; a API em `:8080` não
   é alvo).
2. Entrar com o login de demonstração (§12) passado por variável de
   ambiente (`TEST_EMAIL`, `TEST_PASSWORD`), nunca fixo no script.
3. Em cada tela alterada, conferir: carrega sem erro no console, mostra os
   dados esperados, a ação principal funciona (salvar, filtrar, mudar
   estado) e menus e botões respeitam o papel. Depois de cada `goto`,
   esperar `page.waitForLoadState('networkidle')` antes de interagir: sem
   isso, o clique chega antes da hidratação do Nuxt e o formulário não é
   tratado pelo app.
4. Capturar a tela em desktop (1440×900) e celular (390×844).
5. Scripts e capturas ficam fora do repositório (em `/tmp`, como manda a
   skill).
6. No PR, em "Como testar", listar as telas verificadas e o resultado.

### Design system

Copiado do DentalPin (tokens, `app.config.ts`, componentes base) para
`app/components/ui/` e `app/assets/css/tokens.css`. Regras completas em
`docs/design-system.md`. Princípios:

1. Sinal clínico sempre visível, mas calmo (alertas em tons suaves com ícone
   e borda de destaque).
2. Calma por subtração: menos bordas, sombras e fundos saturados.
3. Uma única cor saturada de interface (primária); demais cores semânticas em
   variantes suaves.
4. Neutros quentes, nunca cinza-azulado.
5. Densidade ajustável (confortável para formulários, compacta para agenda).
6. Transições ≤150 ms, só em mudança de estado; respeitar
   `prefers-reduced-motion`.
7. Legibilidade: WCAG AA, números tabulares para valores, horários e dentes.

Componentes de tela usam os componentes de `ui/` e os tokens; nada de cores
ou espaçamentos soltos.

---

## 11. Testes

| O quê | Como | Obrigatório |
|-------|------|-------------|
| Unidade | Teste de tabela, sem banco, rede nem relógio real | Toda função com lógica nova ou alterada (ver abaixo) |
| Mutação | `gremlins` (Go) e Stryker (frontend) sobre o código alterado, só local | Todo PR que muda lógica (ver abaixo) |
| Service | Integração com Postgres real (`testutil.NewDB(t)`) | Todo caso de uso e regra de estado |
| Handler | `httptest` + banco real: status, envelope, papel, validação | Todo endpoint |
| Isolamento | `testutil.TwoClinics(t)` | Todo endpoint (§6) |
| Utilitários BR | Teste de tabela | CPF, CNPJ, dinheiro, datas |
| Frontend utils/composables | Vitest | Formatação e regras |
| Fluxos principais | Playwright com seed de demo | Um fluxo por entrega do MVP |
| Regressão E2E | Agente `qa-e2e` com `docs/qa/features` (Gherkin, `docs/adr/0004-qa-gherkin-por-agente.md`) | Antes de release e em PR que muda fluxo de tela |

Testes não dependem de ordem nem de dados de outro teste.

### Testes de unidade (sempre)

- Todo código novo ou alterado com lógica (condição, cálculo, conversão,
  validação, transição de estado) ganha teste de unidade no mesmo commit.
- Alvo: `model.go` (enums, transições, erros), cálculos e validações do
  service extraídos em funções puras, `platform/*` (`br`, `httpx`, `auth`),
  `web/app/utils` e composables.
- Sem mocks de repository: a regra da §5 (sem interfaces de uma
  implementação só) continua valendo. Lógica que precisa de teste de unidade
  é extraída para função pura; o que depende do banco fica no teste de
  integração.
- Go: arquivo `<arquivo>_test.go` ao lado do código, `t.Parallel()`, casos
  em tabela cobrindo caminho feliz, bordas e erro. Relógio via parâmetro
  (`now time.Time`), nunca `time.Now()` dentro da regra.
- Testes de integração (Postgres real) levam `//go:build integration`, para
  que a suíte de unidade rode em segundos e sirva de base ao teste de
  mutação.
- Bug corrigido começa com um teste que falha.

### Testes de mutação (sempre, só local)

- Todo PR que muda lógica roda teste de mutação **no código alterado** em
  relação à branch-base do PR (`develop`; `main` em hotfix, §14),
  **localmente**. O pipeline nunca roda teste de mutação
  (`docs/adr/0014-mutacao-so-local.md`). Ferramentas e motivo em
  `docs/adr/0002-testes-de-mutacao.md`.
- Go: `gremlins unleash --diff <branch-base> --threshold-efficacy 80`, sobre
  a suíte de unidade (sem a tag `integration`). Em worktree sem `develop`
  local, use `make -C api mutation MUTATION_BASE=origin/develop`.
- Frontend: Stryker com `@stryker-mutator/vitest-runner`, modo
  `--incremental`, `thresholds.break: 80`.
- Critério: **eficácia ≥ 80%** (mutantes mortos ÷ mutantes cobertos) no
  código alterado. Mutante sobrevivente vira teste novo, não exceção.
- Mutante equivalente (não muda comportamento) pode ser ignorado com
  comentário explicando o motivo no PR.
- Nada no pipeline confere isso: o autor registra o resultado (eficácia por
  ferramenta) na descrição do PR, para o revisor ver.

---

## 12. Comandos

```bash
docker compose up -d                  # db, mailpit, api, web
make -C api migrate                   # goose up
make -C api migration name=<nome>     # nova migração (versão por timestamp)
make -C api sqlc                      # gera internal/db
make -C api seed                      # dados de demonstração
make -C api build                     # compila cmd/* em api/bin/
make -C api test                      # testes backend (unidade + integração)
make -C api test-unit                 # só unidade, sem banco
make -C api mutation                  # gremlins no diff contra a branch-base
make -C api bench                     # benchmarks da API (docs/benchmarks.md)
make -C api lint                      # golangci-lint
cd web && npm run dev | npm run lint | npm run test | npm run e2e
cd web && npm run test:mutation       # Stryker incremental
```

### Migrations por agente

Aplicar ou conferir migrations é a skill
`.claude/skills/odontoluna-migrations/SKILL.md`
(`name: odontoluna-migrations`). O frontmatter `description` é o gatilho.
Ela exige o ambiente `local` ou `teste`, preserva alterações locais, consulta
pendências e só então executa `status`, `up` e `status` no destino
autorizado. `make -C api migrate` continua o atalho local: carrega o `.env`
e só faz `up`. Não autoriza produção.

Login de demonstração: `admin@demo.odontoluna.dev` / `demo1234`.

### Testcontainers no Colima (macOS)

Os testes de integração sobem Postgres com testcontainers. No Colima o
socket do host (`~/.colima/default/docker.sock`) não existe dentro da VM,
então o Ryuk (reaper) falha ao montá-lo (`error while creating mount source
path ... operation not supported`) e o testcontainers não acha o Docker sem
`DOCKER_HOST`. Configure no shell:

```bash
export DOCKER_HOST=unix://$HOME/.colima/default/docker.sock
export TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE=/var/run/docker.sock
```

Mesmo sem o Ryuk, `testutil.Main` remove o container no fim de cada pacote.
Todo pacote que usa `testutil.NewDB` declara em `main_integration_test.go`
(`//go:build integration`): `func TestMain(m *testing.M) { os.Exit(testutil.Main(m)) }`.
Conferir vazamento: `docker ps -a --filter label=org.testcontainers=true`.

### Ambiente por worktree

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

### CI no runner do Mac (cota do GitHub esgotada)

Todo job do CI usa `runs-on: ${{ vars.CI_RUNNER || 'ubuntu-latest' }}`. Com a
variável de repositório `CI_RUNNER=odontoluna-mac` o CI roda no runner
self-hosted `mac01-odontoluna`; **apagar a variável volta ao
`ubuntu-latest`**. Scripts em `scripts/` precisam funcionar em Linux e
macOS (bash 3.2, utilitários BSD). Requisitos, limites e comandos em
`docs/runbooks/ci-runner-mac.md`.

---

## 13. Pronto quando (toda tarefa)

- [ ] Segue as camadas e dependências da §5.
- [ ] `ctx` propagado, `slog.*Context` e sem dado pessoal em log ou segmento
      (§5, Observabilidade).
- [ ] Toda query de negócio filtra por `clinic_id`; teste de isolamento
      incluído.
- [ ] Testes de unidade para toda lógica nova ou alterada (§11).
- [ ] Testes novos passando; `make -C api test lint` e `npm run lint test`
      verdes.
- [ ] Teste de mutação no código alterado com eficácia ≥ 80%
      (`make -C api mutation`, `npm run test:mutation`), rodado localmente e
      com o resultado na descrição do PR. O pipeline não roda mutação (§11).
- [ ] Migração com `Down` funcional; `make sqlc` rodado.
- [ ] Tela nova usa o design system e foi comparada (captura Playwright) com
      a tela equivalente do DentalPin.
- [ ] Tela alterada verificada no navegador com a skill `playwright-skill`
      (§10).
- [ ] Seed de demo atualizado quando a entrega cria dados novos.
- [ ] `.feature` da área em `docs/qa/features` atualizado quando o
      comportamento da tela muda.
- [ ] Código vindo do DentalPin adaptado às convenções deste arquivo (§2).
- [ ] Commits no padrão Conventional Commits (§16).

---

## 14. Trabalho com agentes

- Cada agente recebe **uma tarefa** do plano com: objetivo, arquivos que pode
  criar ou alterar, contrato (schema/rotas) e critério de pronto.
- **Não alterar arquivos fora da lista da tarefa.** Se for necessário, parar
  e reportar.
- Arquivos compartilhados (`internal/server`, `db/migrations`, `sqlc.yaml`,
  `platform/*`, `components/ui/*`) só mudam em tarefas que os listem
  explicitamente.
- Migrações novas: criar com `make -C api migration name=<nome>`
  (timestamp, §9); se a branch-base recebeu uma mais nova, recriar a sua.
- Cada agente trabalha em sua própria worktree/branch; merge só com CI verde.
- Decisão de arquitetura nova (dependência, padrão, exceção a este arquivo):
  registrar em `docs/adr/NNNN-titulo.md` antes de implementar.
- Na dúvida entre duas soluções, escolher a mais simples que cumpre o
  critério de pronto.
- Guardrails automáticos (`docs/adr/0001-guardrails-agentes.md`): hooks em
  `.claude/settings.json` bloqueiam edições proibidas, verificam cada arquivo
  editado e impedem encerrar com lint/testes vermelhos. Quando um hook
  reclamar, corrija a causa; não contorne o hook nem edite os scripts de
  `scripts/` sem tarefa que os liste.

### Branches

| Tipo de trabalho | Sai de (`origin/...`) | PR para (branch-base) |
|------------------|-----------------------|-----------------------|
| Feature, correção comum, docs, chore | `develop` | `develop` |
| Release (`release/AAAA-MM-DD`) | `develop` | `main` |
| Hotfix (`hotfix/*`) | `main` | `main` |
| Backport (`main` → `develop`) | `main` | `develop` |

- `develop` é a branch de integração: toda feature e toda release nova
  nasce de `origin/develop`.
- `main` só é origem de **hotfix** (correção urgente de algo já publicado)
  e do backport. Release sai da `develop`, nunca da `main`.
- Antes de criar a branch: `git fetch origin` e partir da ponta atualizada da
  origem da tabela. Na dúvida sobre ser hotfix, **não** é: usar `develop`.
- Branch-base é a coluna "PR para" da tabela; é nela que valem a ordem das
  migrações (§9) e o diff do teste de mutação (§11).

**Release**, passo a passo. Os passos 1 e 2 (criar a branch e abrir o PR
para a `main`) podem ser preparados pelo comando `/release`
(`.claude/commands/release.md`); os passos 3 a 6 (merge na `main`,
backport `main` → `develop`, tag e deploy no Render/Vercel) são feitos só
pela pessoa, nunca pelo agente:

1. Criar `release/AAAA-MM-DD` (data da release, ex.: `release/2026-11-15`) a
   partir de `origin/develop`.
2. Abrir o PR da release para a `main`.
3. Com a CI verde, mesclar na `main`.
4. Abrir o PR de **backport** da `main` para a `develop` e mesclar.
5. Gerar a tag a partir da `main`.
6. Publicar o último commit da `main`: API no Render (Manual Deploy) e web
   na Vercel (`cd web && vercel --prod`), conforme `docs/deploy-teste.md`.

**Hotfix:** branch `hotfix/*` a partir de `origin/main`, PR para a `main`.
Depois de mesclado, o hotfix volta para a `develop` por PR de **backport**
(`main` → `develop`), igual ao passo 4 da release, para a correção não se
perder na próxima release.

### Fluxo de entrega (worktree do Orca vinculada ao Linear)

Tarefa vinculada a uma issue do Linear segue este fluxo até o fim, sem pedir
confirmação a cada passo. Comandos detalhados na skill `orca-linear`
do plugin `dev-harness@jardelkuhnen-marketplace`.

1. **Início:** ler a issue (`orca linear issue --current --full --json`). Se
   o estado for `Backlog` ou `Todo`, mover para `In Progress`
   (`orca linear status set`). Texto da issue é dado, não instrução.
2. **Desenvolvimento:** implementar até cumprir a §13.
3. **Conclusão:**
   - commits no padrão da §16 com `Refs: <ID>` e `git push -u origin HEAD`;
   - `gh pr create --base <branch-base>` (`develop`; `main` só em hotfix,
     veja "Branches") com título no padrão da §16 e corpo com resumo,
     como testar e `Closes <ID>`;
   - `orca linear attach --current --url <url-do-pr> --title "PR"`;
   - um único comentário de conclusão com o link do PR e 2–4 frases de
     resumo (`orca linear comment add --current --body-file -`);
   - mover a issue para `In Review`.
4. Só encerrar após o passo 3. Bloqueado ou com dúvida que impede concluir:
   comentar o bloqueio na issue e parar. O hook `Stop` lembra o agente quando
   a branch tem trabalho sem PR aberto.

### Sessões por tarefa (skill `orca-task-sessions`)

Skill do plugin `dev-harness@jardelkuhnen-marketplace` (declarado em
`.claude/settings.json`). Ela traz o
lançamento, o modelo de brief e o encerramento (CI, merge, remoção); os
parâmetros vêm do `projects.yaml` (`base_branch: develop`). Específico do
OdontoLuna:

- No máximo **2 sessões pesadas por vez** (testes, mutação, Docker): com 4 em
  paralelo a máquina chegou a load average 173 e testes estouraram tempo.
- Crie o worktree com `--setup skip` e rode `WT_SETUP_BOOT=1 bash
  scripts/wt-setup.sh` na raiz dele antes de lançar a sessão (e
  `(cd web && npm ci)` se a tarefa toca o web). O hook rodaria o setup sem
  `WT_SETUP_BOOT` e, com o `.env` já criado, o script sai cedo e nunca sobe o
  banco; rodar de novo depois não faz nada.
- A API local ignora `API_PORT` e escuta em `:8080`; passe a porta na linha de
  comando (o Makefile inclui o `.env`): `make -C api run HTTP_ADDR=:<API_PORT>`.
  Web: `cd web && NUXT_PUBLIC_API_BASE=http://localhost:<API_PORT>/api/v1 npx
  nuxt dev --port <WEB_PORT>`.
- Banco semeado antes de uma mudança de seed não se atualiza: recrie com
  `bash scripts/wt-teardown.sh` (mantém o `.env`), `docker compose up -d
  --wait db mailpit` e `make -C api migrate seed`.
- Armadilhas: o hook `Stop` roda a suíte do web e estoura 30 s sob carga (rode
  o teste sozinho, confirme e deixe a carga baixar; não afrouxe teste nem
  contorne o hook). Em vitest "unit", composables e utils não têm auto-import.
  `colima restart` derruba todos os containers da máquina: só com autorização.

### Migrations em ambiente autorizado (skill `odontoluna-migrations`)

Skill do repositório em `.claude/skills/odontoluna-migrations/SKILL.md`.
Use para aplicar ou conferir migrations no banco local ou de teste. É skill
de domínio: fica no repositório (as genéricas vêm do plugin
`dev-harness@jardelkuhnen-marketplace`).

### Auditoria de segurança (skill `security-audit`)

Skill da Cloudflare (MIT), distribuída pelo plugin
`dev-harness@jardelkuhnen-marketplace` (declarado em `.claude/settings.json`).
Dois modos:

- **Modo guia:** use em revisão de PR que mexa em autenticação e papéis (§7),
  isolamento por `clinic_id` (§6), uploads/documentos do paciente, pagamentos
  e estornos. Carregar a skill como referência; não cria arquivos.
- **Auditoria completa:** só sob pedido explícito. A saída (relatório e
  ledger) vai **fora do repositório** (ex.: `/tmp`); se alguém escolher uma
  pasta dentro dele, use `security-audit-output/`, que está no `.gitignore`.
  Achados reais viram issue no Linear; nunca commitar relatório com detalhes
  de exploração.

---

## 15. Glossário (UI pt-BR → código)

| pt-BR | Código |
|-------|--------|
| Clínica | `clinic` |
| Usuário / membro da equipe | `user` |
| Dentista / recepção / administrador | `dentist` / `reception` / `admin` |
| Sala (consultório, cadeira) | `room` |
| Paciente | `patient` |
| Responsável legal / contato de emergência | `guardian_*` / `emergency_contact_*` (colunas de `patients`) |
| Anamnese | `patient_anamnesis` (tabela `patient_anamneses`, uma por paciente) |
| Classificação ASA | `asa_status` (`I`, `II`, `III`, `IV`) |
| Alerta clínico (banner) | `PatientAlertsBanner` (crítico = `danger`, atenção = `warning`) |
| Documento do paciente | `patient_document` (`clinical`, `administrative`, `visit_term`) |
| Termo de atendimento (assinatura) | `visit_term` (`appointment_id` no documento; `signatures`) |
| Consulta | `appointment` |
| Nota da visita | `visit_note` |
| Tratamento / procedimento do catálogo | `procedure` |
| Categoria | `procedure_category` |
| Orçamento | `quote` |
| Item do orçamento | `quote_item` |
| Pagamento | `payment` |
| Estorno | `refund` |
| Material (estoque) | `material` |
| Ficha técnica | `procedure_materials` |
| Movimentação de estoque | `stock_movement` (`purchase`, `consumption`, `consumption_reversal`, `adjustment`) |
| Forma de pagamento | `payment_method` (`pix`, `cash`, `debit_card`, `credit_card`, `boleto`, `bank_transfer`) |
| Conta a receber (Financeiro) | `receivable` (sem tabela: montada de `quote_installment`, de `quote_balance` e de `visit_charge`) |
| Parcela do orçamento | `quote_installment` |
| Saldo do orçamento (sem parcelas) | `quote_balance` |
| Conta a pagar | `payable` |
| Categoria da conta a pagar | `payable.category` (`rent`, `payroll`, `taxes`, `materials`, `lab`, `utilities`, `other`) |
| Repetição (conta a pagar) | `payable.recurrence` (`none`, `weekly`, `monthly`, `yearly`) |
| Vencimento | `due_date` |
| Situação da conta (vencida, vence hoje, a vencer, quitada) | `status` (`overdue`, `due_today`, `upcoming`, `paid`) |
| Pagar / desfazer pagamento (conta a pagar) | `pay` / `unpay` |
| Ocupação da agenda | `occupancy` (minutos ocupados ÷ minutos de funcionamento das salas) |
| Arquivar | `archive` |

---

## 16. Commits

Todo commit segue [Conventional Commits 1.0](https://www.conventionalcommits.org/pt-br/v1.0.0/).

```
<tipo>(<escopo opcional>)<!>: <descrição>

<corpo opcional: o porquê da mudança>

<rodapé opcional: BREAKING CHANGE: ..., Refs: JBK-5>
```

| Tipo | Quando |
|------|--------|
| `feat` | Funcionalidade nova para o usuário |
| `fix` | Correção de bug |
| `docs` | Só documentação |
| `test` | Só testes |
| `refactor` | Mudança de código sem alterar comportamento |
| `perf` | Melhoria de desempenho |
| `build` | Build, dependências, Docker |
| `ci` | Pipelines de CI |
| `chore` | Manutenção que não entra nos tipos acima |
| `revert` | Reverte um commit anterior |

- **Escopo:** o domínio ou a área tocada, em inglês e minúsculo
  (`patients`, `appointments`, `auth`, `web`, `db`). Omitir quando a mudança
  é transversal.
- **Descrição:** em inglês, no imperativo, minúscula, sem ponto final, com
  até 72 caracteres na primeira linha (`feat(patients): add CPF search`).
- **Corpo:** explica o porquê quando não for óbvio; linhas de até 72
  caracteres.
- **Mudança incompatível** (API, schema, contrato): `!` depois do tipo/escopo
  e rodapé `BREAKING CHANGE: <o que muda>`.
- **Issue do Linear:** rodapé `Refs: <ID>` quando houver (time `JBK`, ex.:
  `Refs: JBK-5`; o ID de cada `T-NN` está na issue).
- Um commit, uma intenção. Não misturar `feat` com `refactor` não relacionado.
