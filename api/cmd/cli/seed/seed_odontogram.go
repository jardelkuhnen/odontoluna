package seed

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/odontogram"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

// demoOdontogram é o odontograma do paciente do aparelho fixo: restaurações
// feitas, uma cárie planejada, dente ausente, coroa, extração indicada e
// bráquetes nos dentes anteriores.
func demoOdontogram() []odontogram.Change {
	const existing, planned = odontogram.StatusExisting, odontogram.StatusPlanned
	changes := []odontogram.Change{
		{Tooth: 36, Surface: odontogram.SurfaceOcclusal, Kind: odontogram.KindRestoration, Status: existing},
		{Tooth: 26, Surface: odontogram.SurfaceMesial, Kind: odontogram.KindRestoration, Status: existing},
		{Tooth: 26, Surface: odontogram.SurfaceOcclusal, Kind: odontogram.KindRestoration, Status: existing},
		{Tooth: 16, Surface: odontogram.SurfaceDistal, Kind: odontogram.KindCavity, Status: planned},
		{Tooth: 46, Kind: odontogram.KindCrown, Status: existing},
		{Tooth: 18, Kind: odontogram.KindAbsent, Status: existing},
		{Tooth: 28, Kind: odontogram.KindExtraction, Status: planned},
	}
	// Caninos a caninos, em cima e embaixo.
	for _, tooth := range []int16{13, 12, 11, 21, 22, 23, 33, 32, 31, 41, 42, 43} {
		changes = append(changes, odontogram.Change{Tooth: tooth, Kind: odontogram.KindBracket, Status: existing})
	}
	return changes
}

// seedOdontogram grava o odontograma do paciente do aparelho fixo, com o
// dentista demo como autor. Se o paciente já tem marcações, não faz nada.
func seedOdontogram(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID) error {
	q := db.New(pool)
	patientsSvc := patients.NewService(patients.NewRepository(q))
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	usersSvc := users.NewService(pool, users.NewRepository(q))
	roomsSvc := rooms.NewService(rooms.NewRepository(q))
	invSvc := inventory.NewService(pool, inventory.NewRepository(q), proceduresSvc)
	apptSvc := appointments.NewService(pool, appointments.NewRepository(q), patientsSvc, roomsSvc, usersSvc, proceduresSvc, invSvc)
	svc := odontogram.NewService(pool, odontogram.NewRepository(q), patientsSvc, apptSvc)

	patientID, err := patientIDByCPF(ctx, patientsSvc, clinicID, demoPatients[orthoPatient])
	if err != nil {
		return err
	}
	have, err := svc.List(ctx, clinicID, patientID)
	if err != nil {
		return fmt.Errorf("list odontogram: %w", err)
	}
	if len(have) > 0 {
		return nil
	}
	dentist, err := q.GetUserByEmail(ctx, demoUsers[1].email)
	if err != nil {
		return fmt.Errorf("get demo dentist: %w", err)
	}
	for _, c := range demoOdontogram() {
		if _, err := svc.Set(ctx, clinicID, patientID, dentist.ID, c, nil); err != nil {
			return fmt.Errorf("seed odontogram tooth %d %s: %w", c.Tooth, c.Kind, err)
		}
	}
	return nil
}
