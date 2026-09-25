// Package server monta o router e injeta as dependências (AGENTS.md §5):
// pool → repositories → services → handlers → router.
package server

import (
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/config"
)

// New devolve o handler HTTP da API. Cada domínio cria aqui seu repository,
// service e handler e os passa para routes.
func New(cfg config.Config, logger *slog.Logger, pool *pgxpool.Pool) http.Handler {
	return routes(cfg, logger, pool.Ping)
}
