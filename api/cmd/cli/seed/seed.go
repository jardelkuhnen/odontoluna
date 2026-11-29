// Package seed grava os dados de demonstração (make -C api seed). Cada
// etapa é idempotente: rodar de novo não duplica nada.
package seed

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
)

// Demo grava a clínica demo, a equipe, o catálogo, os pacientes e a agenda
// da semana corrente numa transação, depois os orçamentos, os pagamentos, o
// financeiro (contas a receber e a pagar), as anamneses e o restante, e devolve o id da clínica.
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
		if err = seedPatients(ctx, q, clinicID); err != nil {
			return err
		}
		return seedAppointments(ctx, q, clinicID, time.Now())
	})
	if err != nil {
		return clinicID, err
	}
	// Fora da transação: os services abrem a sua. O estoque vem antes das
	// conclusões, que dão a baixa.
	if err = seedInventory(ctx, pool, clinicID); err != nil {
		return clinicID, err
	}
	if err = completeFinishedAppointments(ctx, pool, clinicID, time.Now()); err != nil {
		return clinicID, err
	}
	if err = seedQuotes(ctx, pool, clinicID, time.Now()); err != nil {
		return clinicID, err
	}
	if err = seedPayments(ctx, pool, clinicID, time.Now()); err != nil {
		return clinicID, err
	}
	if err = seedInstallments(ctx, pool, clinicID, time.Now()); err != nil {
		return clinicID, err
	}
	if err = seedPlans(ctx, pool, clinicID, time.Now()); err != nil {
		return clinicID, err
	}
	if err = seedVisitPayments(ctx, pool, clinicID, time.Now()); err != nil {
		return clinicID, err
	}
	if err = seedStandaloneCharges(ctx, pool, clinicID, time.Now()); err != nil {
		return clinicID, err
	}
	if err = seedReceivables(ctx, pool, clinicID, time.Now()); err != nil {
		return clinicID, err
	}
	if err = seedPayables(ctx, pool, clinicID, time.Now()); err != nil {
		return clinicID, err
	}
	if err = seedOdontogram(ctx, pool, clinicID); err != nil {
		return clinicID, err
	}
	if err = seedAnamneses(ctx, pool, clinicID); err != nil {
		return clinicID, err
	}
	return clinicID, seedStockCount(ctx, pool, clinicID)
}
