# OdontoLuna

SaaS de gestão para clínicas odontológicas brasileiras. Arquitetura,
convenções e regras de trabalho em [`AGENTS.md`](AGENTS.md); produto em
[`docs/rfc/0001-produto.md`](docs/rfc/0001-produto.md) e plano em
[`docs/roadmap.md`](docs/roadmap.md).

## Requisitos

- Docker com Compose v2.24+
- Go 1.27+
- Node 22 (para o frontend em `web/`)
- `jq` (usado pelos hooks dos agentes)

## Primeira execução

```bash
cp .env.example .env
make -C api tools                 # instala sqlc e vxlint (mesmas versões da CI), golangci-lint e gremlins (só local)
docker compose up -d db mailpit   # Postgres em :5432, Mailpit em :8025
make -C api run                   # API em http://localhost:8080 (GET /healthz)
```

Ou tudo em containers, incluindo API e frontend:

```bash
docker compose up -d
```

| Serviço | Endereço |
|---------|----------|
| API | http://localhost:8080 |
| Web | http://localhost:3000 |
| Mailpit (e-mails enviados) | http://localhost:8025 |
| Postgres | `postgres://odontoluna:odontoluna@localhost:5432/odontoluna` |

## Comandos

```bash
make -C api run       # servidor HTTP
make -C api test      # testes backend: unidade + integração (Postgres real via testcontainers)
make -C api test-unit # só unidade, sem Docker
make -C api mutation  # teste de mutação no código alterado desde a develop (eficácia ≥ 80%)
make -C api lint      # vxlint sobre api/.golangci.yml, inclui a checagem de camadas
make -C api sqlc      # gera api/internal/db a partir de db/queries e migrações
make -C api migrate   # aplica migrações
make -C api seed      # dados de demonstração
cd web && npm run dev | npm run lint | npm run test | npm run e2e
```

`make` carrega o `.env` da raiz, se existir.

Com Colima, o testcontainers precisa saber onde está o Docker:

```bash
export DOCKER_HOST="unix://$HOME/.colima/default/docker.sock"
export TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE=/var/run/docker.sock
```

Login de demonstração: `admin@demo.odontoluna.dev` / `demo1234`.
