// Package seed grava os dados de demonstração (make -C api seed). Cada
// etapa é idempotente: rodar de novo não duplica nada.
package seed

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
)

// Demo grava a clínica demo e sua equipe numa transação só e devolve o id
// da clínica.
func Demo(ctx context.Context, pool *pgxpool.Pool) (uuid.UUID, error) {
	var clinicID uuid.UUID
	err := database.WithTx(ctx, pool, func(q *db.Queries) error {
		var err error
		clinicID, err = seedClinic(ctx, q)
		return err
	})
	return clinicID, err
}
