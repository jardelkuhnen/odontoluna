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

// Demo grava a clínica demo, a equipe, o catálogo e os pacientes numa
// transação só e devolve o id
// da clínica.
func Demo(ctx context.Context, pool *pgxpool.Pool) (uuid.UUID, error) {
	var clinicID uuid.UUID
	err := database.WithTx(ctx, pool, func(q *db.Queries) error {
		var err error
		if clinicID, err = seedClinic(ctx, q); err != nil {
			return err
		}
		if err = seedCatalog(ctx, pool, q, clinicID); err != nil {
			return err
		}
		return seedPatients(ctx, q, clinicID)
	})
	return clinicID, err
}
