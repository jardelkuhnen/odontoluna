// Package database cria o pool do Postgres e abre transações.
package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// New cria o pool sem conectar: a API sobe com o banco fora do ar e o
// /healthz responde 503 até ele voltar.
func New(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	return pool, nil
}

// WithTx roda fn numa transação: commit se fn devolve nil, rollback se
// devolve erro ou entra em pânico.
//
// TODO(T-03): com o pacote gerado pelo sqlc, o callback passa a receber
// *db.Queries (AGENTS.md §5).
func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, fn)
}
