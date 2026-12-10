# Comandos do backend (AGENTS.md §12). Variáveis do ../.env, se existir.
-include ../.env
export

# Mesmas versões da CI (.github/workflows/ci.yml).
SQLC_VERSION          := v1.29.0
GOLANGCI_LINT_VERSION := v2.14.0
VXC_VERSION           := v0.4.0
GREMLINS_VERSION      := v0.6.0

# Base do teste de mutação local (diff contra a branch-base do PR). Sem `develop`
# local, use MUTATION_BASE=origin/develop. A CI nunca roda mutação (ADR 0014).
MUTATION_BASE ?= develop

# Benchmarks (docs/benchmarks.md): tempo por rodada e repetições. Poucas
# repetições curtas mantêm a CI rápida; benchstat precisa de COUNT >= 5.
BENCH_TIME  ?= 300ms
BENCH_COUNT ?= 6
BENCH       ?= .

.PHONY: run build test test-unit bench mutation lint lint-golangci migrate migration sqlc seed tools migrate-remote seed-remote docker-build

run:
	go run ./cmd/api

# Binários de cmd/* em bin/ (ignorado pelo git).
build:
	go build -o bin/ ./cmd/...

# Unidade + integração (Postgres real via testcontainers; precisa de Docker).
test:
	go test -tags integration ./...

# Só unidade, sem banco: base do teste de mutação.
test-unit:
	go test ./...

# Benchmarks da API contra Postgres real (precisa de Docker). O dataset de
# ~55 mil consultas é semeado uma vez por execução. Para comparar com a
# develop: make bench > novo.txt, e benchstat base.txt novo.txt.
bench:
	go test -tags integration -run '^$$' -bench '$(BENCH)' -benchtime $(BENCH_TIME) -count $(BENCH_COUNT) ./internal/bench/

# Mutação no código alterado desde MUTATION_BASE (limites em .gremlins.yaml).
# O gremlins compara caminhos relativos ao módulo; diff.relative faz o git
# diff, rodado de dentro de api/, sair sem o prefixo api/.
# Sem nenhum mutante coberto por teste de unidade (mudança só em SQL,
# repository, seed) o gremlins calcula eficácia 0% e reprova; pelo ADR 0002
# mutante não coberto não conta, então esse caso passa.
mutation:
	@log=$$(mktemp); \
	GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=diff.relative GIT_CONFIG_VALUE_0=true \
		gremlins unleash --config .gremlins.yaml --diff $(MUTATION_BASE) . >$$log 2>&1; \
	status=$$?; cat $$log; \
	if [ $$status -eq 10 ] && grep -q 'Killed: 0, Lived: 0,' $$log; then \
		echo "mutation: nenhum mutante coberto por teste de unidade no código alterado"; status=0; \
	fi; \
	rm -f $$log; exit $$status

# vxlint lê o mesmo .golangci.yml (camadas via depguard, tag integration).
# O golangci-lint fica como referência e é o que o hook Stop do plugin roda
# (ADR 0017).
lint:
	vxlint .

lint-golangci:
	golangci-lint run ./...

migrate:
	go run ./cmd/cli migrate up

# Nova migração com versão por timestamp: make migration name=add_rooms
migration:
	@test -n "$(name)" || { echo "uso: make migration name=<nome>" >&2; exit 2; }
	go run ./cmd/cli migrate create $(name)

sqlc:
	sqlc generate

seed:
	go run ./cmd/cli seed demo

# Banco remoto (Supabase, docs/deploy-teste.md). REMOTE_DATABASE_URL vem do
# ambiente e substitui o DATABASE_URL do ../.env, para um .env local nunca
# apontar estes alvos para o banco errado. Use a URL do session pooler
# (porta 5432) ou a direta: o goose não funciona no transaction pooler.
migrate-remote:
	@test -n "$(REMOTE_DATABASE_URL)" || { echo "defina REMOTE_DATABASE_URL (docs/deploy-teste.md)" >&2; exit 2; }
	DATABASE_URL="$(REMOTE_DATABASE_URL)" go run ./cmd/cli migrate up

seed-remote:
	@test -n "$(REMOTE_DATABASE_URL)" || { echo "defina REMOTE_DATABASE_URL (docs/deploy-teste.md)" >&2; exit 2; }
	DATABASE_URL="$(REMOTE_DATABASE_URL)" go run ./cmd/cli seed demo

# Imagem da API, a mesma que o Render roda.
docker-build:
	docker build -t odontoluna-api:local .

# Instala sqlc, vxlint, golangci-lint e gremlins em $(go env GOPATH)/bin.
tools:
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)
	go install github.com/versatile-sh/vxc/lint/cmd/vxlint@$(VXC_VERSION)
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	go install github.com/go-gremlins/gremlins/cmd/gremlins@$(GREMLINS_VERSION)
