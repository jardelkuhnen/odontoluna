# Arquitetura do backend

Stack, estrutura do repositório e camadas da API Go. Resumo obrigatório no
[`AGENTS.md`](../../AGENTS.md); este arquivo é o detalhe (antigas §3, §4 e
§5 do AGENTS.md).

## Stack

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
| Lint backend | `vxlint` sobre `api/.golangci.yml` ([ADR 0017](../adr/0017-vxlint-no-lugar-do-golangci-lint.md)); `golangci-lint` como referência |
| Frontend | Nuxt 4, Vue 3, Nuxt UI 4, Tailwind 4, TypeScript strict |
| Testes frontend | Vitest (unidade) + Playwright (fluxos) |
| Lint frontend | ESLint |
| Local | Docker Compose (api, web, db, mailpit, minio) |

**Dependências novas** só com justificativa no PR. Preferir a biblioteca
padrão do Go.

## Estrutura do repositório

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
    <feature>/                # uma pasta por domínio (ver abaixo)
    db/                       # código gerado pelo sqlc (não editar)
    server/                   # montagem do router e injeção de dependências
  db/
    migrations/               # goose, linear: 20261018120000_create_rooms.sql
    queries/<feature>.sql     # queries sqlc por domínio
  sqlc.yaml
  Makefile
web/                          # frontend Nuxt (ver docs/frontend.md)
  app/
    pages/                    # rotas
    components/
      ui/                     # design system (base)
      <feature>/              # componentes de um domínio
    composables/              # useApi, useAuth, use<Feature>
    layouts/
    middleware/               # auth e papel
    utils/                    # formatação BR (moeda, CPF, datas)
    types/                    # tipos da API
    assets/css/               # tokens do design system
docs/                         # rfc/, adr/, runbooks/, qa/ e as referências do AGENTS.md
docker-compose.yml
AGENTS.md
CLAUDE.md                     # aponta para o AGENTS.md
```

## Camadas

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
  `receivables → payments → quotes` ([ADR 0013](../adr/0013-financeiro-receber-e-pagar.md)),
  `appointments ← odontogram → patients` (`odontogram` não importa plano nem
  orçamento; a partir da JBK-193 `treatmentplans` e `quotes` usam o service dele, [ADR 0016](../adr/0016-odontograma-ligado-ao-plano-e-orcamento.md)),
  e `payables` e `occupancy` só com `platform`: não importam nem são
  importados por nenhum domínio. `occupancy` (ocupação da agenda) lê horário
  de funcionamento, salas e consultas com queries próprias, sem importar
  `clinichours`, `rooms` nem `appointments`. `receivables` não tem tabela de
  conta a receber: lê pacientes e cobranças de visita com queries próprias
  (joins), sem importar esses domínios.
- `platform` não importa nenhum domínio.
- **Sem interfaces de uma implementação só.** Services recebem structs
  concretas; testes usam Postgres real. Interfaces só para dependências
  externas trocáveis em teste (ex.: `mail.Sender`, provedores de pagamento
  ou nota fiscal).
- Sem barramento de eventos, sem registro de módulos, sem plugins. Se uma
  ação precisa disparar outra, o service chama diretamente, na mesma
  transação. Para evoluir isso, abrir ADR.

As regras de import são conferidas pelo `depguard` em `api/.golangci.yml`.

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

## Observabilidade (New Relic)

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
