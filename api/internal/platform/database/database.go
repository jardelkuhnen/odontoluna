// Package database cria o pool do Postgres e abre transações.
package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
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

// WithTx roda fn numa transação, com as queries do sqlc ligadas a ela:
// commit se fn devolve nil, rollback se devolve erro ou entra em pânico.
// Repositories recebem q e não sabem se estão numa transação (AGENTS.md §5).
func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(q *db.Queries) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return fn(db.New(tx))
	})
}
