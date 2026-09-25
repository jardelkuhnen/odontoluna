# Comandos do backend (AGENTS.md §12). Variáveis do ../.env, se existir.
-include ../.env
export

# Mesmas versões da CI (.github/workflows/ci.yml).
SQLC_VERSION          := v1.29.0
GOLANGCI_LINT_VERSION := v2.14.0

.PHONY: run build test lint migrate sqlc seed tools

run:
	go run ./cmd/api

# Binários de cmd/* em bin/ (ignorado pelo git).
build:
	go build -o bin/ ./cmd/...

test:
	go test ./...

lint:
	golangci-lint run ./...

migrate:
	go run ./cmd/cli migrate up

# Sem queries o sqlc falha; até a primeira (T-03) não há o que gerar.
sqlc:
	@if ls db/queries/*.sql >/dev/null 2>&1; then sqlc generate; else echo "sqlc: nenhuma query em db/queries"; fi

seed:
	go run ./cmd/cli seed demo

# Instala sqlc e golangci-lint em $(go env GOPATH)/bin.
tools:
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
