//go:build integration

package appointments_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

// Gravação com status lido antes de uma mudança simultânea não sobrescreve
// a mudança: devolve ErrChanged (409).
func TestStaleStatusIsRejected(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	q := db.New(env.Pool)
	patientsSvc := patients.NewService(patients.NewRepository(q))
	roomsSvc := rooms.NewService(rooms.NewRepository(q))
	repo := appointments.NewRepository(q)
	proceduresSvc := procedures.NewService(env.Pool, procedures.NewRepository(q))
	svc := appointments.NewService(env.Pool, repo, patientsSvc, roomsSvc, users.NewService(env.Pool, users.NewRepository(q)),
		proceduresSvc, inventory.NewService(env.Pool, inventory.NewRepository(q), proceduresSvc))

	clinicID := env.A.Clinic.ID
	p, err := patientsSvc.Create(ctx, clinicID, patients.Data{FullName: "Ana"})
	require.NoError(t, err)
	room, err := roomsSvc.Create(ctx, clinicID, rooms.Data{Name: "Sala 1", Color: "#336699"})
	require.NoError(t, err)
	start := time.Date(2030, 1, 7, 12, 0, 0, 0, time.UTC)
	sch := appointments.Schedule{DentistID: env.A.Dentist.ID, RoomID: room.ID, StartsAt: start, EndsAt: start.Add(time.Hour)}
	a, err := svc.Create(ctx, clinicID, p.ID, sch)
	require.NoError(t, err)

	// Outra requisição confirmou a consulta depois da leitura (scheduled).
	_, err = svc.SetStatus(ctx, clinicID, env.A.Dentist.ID, a.ID, appointments.StatusConfirmed, nil, nil, nil, nil)
	require.NoError(t, err)

	err = repo.SetStatus(ctx, clinicID, a.ID, appointments.StatusScheduled, appointments.StatusCancelled, nil)
	assert.ErrorIs(t, err, appointments.ErrChanged)
	err = repo.UpdateSchedule(ctx, clinicID, a.ID, appointments.StatusScheduled, sch)
	assert.ErrorIs(t, err, appointments.ErrChanged)

	got, err := svc.Get(ctx, clinicID, a.ID)
	require.NoError(t, err)
	assert.Equal(t, appointments.StatusConfirmed, got.Status)

	// De outra clínica, nada é gravado.
	err = repo.SetStatus(ctx, env.B.Clinic.ID, a.ID, appointments.StatusConfirmed, appointments.StatusCancelled, nil)
	assert.ErrorIs(t, err, appointments.ErrChanged)
	_, err = svc.Get(ctx, env.B.Clinic.ID, a.ID)
	assert.ErrorIs(t, err, appointments.ErrAppointmentNotFound)
}

// UpdateIf e CancelIf só gravam se a consulta ainda está no status que quem
// chama viu; a clínica e o status final continuam valendo.
func TestUpdateIfAndCancelIfGuardTheStatus(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	q := db.New(env.Pool)
	patientsSvc := patients.NewService(patients.NewRepository(q))
	roomsSvc := rooms.NewService(rooms.NewRepository(q))
	proceduresSvc := procedures.NewService(env.Pool, procedures.NewRepository(q))
	svc := appointments.NewService(env.Pool, appointments.NewRepository(q), patientsSvc, roomsSvc, users.NewService(env.Pool, users.NewRepository(q)),
		proceduresSvc, inventory.NewService(env.Pool, inventory.NewRepository(q), proceduresSvc))
	clinicID := env.A.Clinic.ID
	p, err := patientsSvc.Create(ctx, clinicID, patients.Data{FullName: "Ana"})
	require.NoError(t, err)
	room, err := roomsSvc.Create(ctx, clinicID, rooms.Data{Name: "Sala 1", Color: "#336699"})
	require.NoError(t, err)
	start := time.Date(2030, 1, 7, 12, 0, 0, 0, time.UTC)
	sch := appointments.Schedule{DentistID: env.A.Dentist.ID, RoomID: room.ID, StartsAt: start, EndsAt: start.Add(time.Hour)}
	moved := sch
	moved.StartsAt, moved.EndsAt = start.Add(24*time.Hour), start.Add(25*time.Hour)

	t.Run("status esperado: grava", func(t *testing.T) {
		a, err := svc.Create(ctx, clinicID, p.ID, sch)
		require.NoError(t, err)
		got, err := svc.UpdateIf(ctx, clinicID, a.ID, appointments.StatusScheduled, moved)
		require.NoError(t, err)
		assert.True(t, got.StartsAt.Equal(moved.StartsAt))
		reason := "teste"
		got, err = svc.CancelIf(ctx, clinicID, a.ID, appointments.StatusScheduled, &reason)
		require.NoError(t, err)
		assert.Equal(t, appointments.StatusCancelled, got.Status)
		require.NotNil(t, got.CancellationReason)
		assert.Equal(t, "teste", *got.CancellationReason)
	})
	t.Run("status diferente do esperado: ErrChanged e nada muda", func(t *testing.T) {
		a, err := svc.Create(ctx, clinicID, p.ID, sch)
		require.NoError(t, err)
		_, err = svc.SetStatus(ctx, clinicID, env.A.Dentist.ID, a.ID, appointments.StatusCheckedIn, nil, nil, nil, nil)
		require.NoError(t, err)
		_, err = svc.UpdateIf(ctx, clinicID, a.ID, appointments.StatusScheduled, moved)
		assert.ErrorIs(t, err, appointments.ErrChanged)
		_, err = svc.CancelIf(ctx, clinicID, a.ID, appointments.StatusScheduled, nil)
		assert.ErrorIs(t, err, appointments.ErrChanged)
		got, err := svc.Get(ctx, clinicID, a.ID)
		require.NoError(t, err)
		assert.Equal(t, appointments.StatusCheckedIn, got.Status)
		assert.True(t, got.StartsAt.Equal(start))
		// Mesmo com o status certo, check-in pode cancelar pela regra de transição, mas não por aqui sem querer.
		got, err = svc.CancelIf(ctx, clinicID, a.ID, appointments.StatusCheckedIn, nil)
		require.NoError(t, err)
		assert.Equal(t, appointments.StatusCancelled, got.Status)
	})
	t.Run("status final não muda", func(t *testing.T) {
		a, err := svc.Create(ctx, clinicID, p.ID, moved)
		require.NoError(t, err)
		_, err = svc.SetStatus(ctx, clinicID, env.A.Dentist.ID, a.ID, appointments.StatusNoShow, nil, nil, nil, nil)
		require.NoError(t, err)
		_, err = svc.UpdateIf(ctx, clinicID, a.ID, appointments.StatusNoShow, sch)
		assert.ErrorIs(t, err, appointments.ErrFinal)
		_, err = svc.CancelIf(ctx, clinicID, a.ID, appointments.StatusNoShow, nil)
		assert.ErrorIs(t, err, appointments.ErrInvalidTransition)
	})
	t.Run("outra clínica não encontra a consulta", func(t *testing.T) {
		a, err := svc.Create(ctx, clinicID, p.ID, sch)
		require.NoError(t, err)
		_, err = svc.UpdateIf(ctx, env.B.Clinic.ID, a.ID, appointments.StatusScheduled, moved)
		assert.ErrorIs(t, err, appointments.ErrAppointmentNotFound)
		_, err = svc.CancelIf(ctx, env.B.Clinic.ID, a.ID, appointments.StatusScheduled, nil)
		assert.ErrorIs(t, err, appointments.ErrAppointmentNotFound)
	})
}
