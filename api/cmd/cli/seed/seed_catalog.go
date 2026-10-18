package seed

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
)

// seedCatalog carrega o catálogo padrão, o mesmo de uma clínica recém-
// cadastrada. SeedDefaults já é idempotente: não faz nada se a clínica tem
// categorias.
func seedCatalog(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, clinicID uuid.UUID) error {
	svc := procedures.NewService(pool, procedures.NewRepository(q))
	return svc.SeedDefaults(ctx, q, clinicID)
}
