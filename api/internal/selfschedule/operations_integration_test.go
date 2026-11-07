//go:build integration

package selfschedule

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinichours"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// patientCase é um paciente identificado com o telefone dele.
type patientCase struct {
	id    Identity
	phone string
}

func (f *fixture) enroll(s side, name string) (patientCase, uuid.UUID) {
	f.t.Helper()
	ph := phone()
	p := f.patient(s, name, ph)
	return patientCase{id: f.identity(s, ph, ""), phone: ph}, p.ID
}

func (f *fixture) mustPropose(p Proposal, err error) Proposal {
	f.t.Helper()
	require.NoError(f.t, err)
	require.NotEqual(f.t, uuid.Nil, p.ConfirmationID)
	return p
}

func TestScheduleNeedsConfirmationAndCreatesTheAppointment(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, anaID := f.enroll(f.a, "Ana Souza")
	start := sp(5, 9, 0)

	prop := f.mustPropose(f.svc.ProposeSchedule(f.ctx, ana.id, start))
	assert.Equal(t, OpSchedule, prop.Operation)
	assert.True(t, f.clock.Now().Add(ConfirmationTTL).Equal(prop.ExpiresAt))
	assert.True(t, start.Equal(prop.StartsAt))
	assert.True(t, start.Add(SlotDuration).Equal(prop.EndsAt))
	assert.Equal(t, f.a.dentist.Name, prop.DentistName)
	assert.Equal(t, "Agendar consulta com "+f.a.dentist.Name+" em terça-feira, 05/03/2030 às 09:00.", prop.Summary)
	assert.Empty(t, f.activeAppts(f.a, 5), "propor não grava nada na agenda")

	res, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
	require.NoError(t, err)
	assert.Equal(t, OpSchedule, res.Operation)
	assert.Equal(t, appointments.StatusScheduled, res.Appointment.Status)
	got := f.getAppt(f.a, res.Appointment.ID)
	assert.Equal(t, anaID, got.PatientID)
	assert.Equal(t, f.a.dentist.ID, got.DentistID)
	assert.Equal(t, f.a.room.ID, got.RoomID)
	assert.True(t, got.StartsAt.Equal(start))
	assert.Nil(t, got.Reason, "nenhum motivo clínico é inventado")
	assert.Len(t, f.activeAppts(f.a, 5), 1)
}

func TestProposeScheduleRejectsInvalidSlots(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, anaID := f.enroll(f.a, "Ana Souza")

	tests := []struct {
		name  string
		start time.Time
		want  error
	}{
		{"fora da grade de 30 min", sp(5, 9, 15), ErrSlotUnavailable},
		{"almoço", sp(5, 12, 0), ErrSlotUnavailable},
		{"antes de abrir", sp(5, 7, 30), ErrSlotUnavailable},
		{"termina depois de fechar", sp(5, 17, 45), ErrSlotUnavailable},
		{"domingo", sp(10, 9, 0), ErrSlotUnavailable},
		{"no passado", sp(4, 8, 0), ErrSlotUnavailable},
		{"agora", sp(4, 9, 0), ErrSlotUnavailable},
		{"além do limite de antecedência", sp(4, 9, 0).Add(91 * 24 * time.Hour), ErrSlotUnavailable},
	}
	for _, tt := range tests {
		_, err := f.svc.ProposeSchedule(f.ctx, ana.id, tt.start)
		assert.Same(t, tt.want, err, tt.name)
	}

	t.Run("o próximo horário depois de agora vale", func(t *testing.T) {
		_, err := f.svc.ProposeSchedule(f.ctx, ana.id, sp(4, 9, 30))
		assert.NoError(t, err)
	})
	t.Run("horário ocupado", func(t *testing.T) {
		other := f.patient(f.a, "Outro Paciente", phone())
		f.appt(f.a, other, sp(5, 10, 0))
		_, err := f.svc.ProposeSchedule(f.ctx, ana.id, sp(5, 10, 0))
		assert.Same(t, ErrSlotUnavailable, err)
		_, err = f.svc.ProposeSchedule(f.ctx, ana.id, sp(5, 9, 30))
		assert.NoError(t, err, "encostar no fim da outra consulta não conflita")
	})
	t.Run("paciente já tem consulta sobreposta", func(t *testing.T) {
		f.addDentist(f.a)
		f.addRoom(f.a, "Sala 2")
		f.apptFor(f.a, f.patientByID(anaID), sp(5, 15, 0), sp(5, 16, 0), nil)
		_, err := f.svc.ProposeSchedule(f.ctx, ana.id, sp(5, 15, 30))
		assert.Same(t, ErrPatientBusy, err)
		_, err = f.svc.ProposeSchedule(f.ctx, ana.id, sp(5, 16, 0))
		assert.NoError(t, err)
	})
}

func (f *fixture) patientByID(id uuid.UUID) patients.Patient {
	f.t.Helper()
	p, err := f.patients.Get(f.ctx, f.a.clinicID, id)
	require.NoError(f.t, err)
	return p
}

func TestConfirmationMissingExpiredAndRepeated(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, _ := f.enroll(f.a, "Ana Souza")
	bia, _ := f.enroll(f.a, "Bia Lima")
	pb, _ := f.enroll(f.b, "Paciente B")

	t.Run("ausente", func(t *testing.T) {
		_, err := f.svc.Confirm(f.ctx, ana.id, uuid.New())
		assert.Same(t, ErrConfirmationNotFound, err)
		_, err = f.svc.Confirm(f.ctx, ana.id, uuid.Nil)
		assert.Same(t, ErrConfirmationNotFound, err)
	})
	t.Run("de outro paciente ou outra clínica é como se não existisse, e não é consumida", func(t *testing.T) {
		prop := f.mustPropose(f.svc.ProposeSchedule(f.ctx, ana.id, sp(5, 9, 0)))
		_, err := f.svc.Confirm(f.ctx, bia.id, prop.ConfirmationID)
		assert.Same(t, ErrConfirmationNotFound, err)
		_, err = f.svc.Confirm(f.ctx, pb.id, prop.ConfirmationID)
		assert.Same(t, ErrConfirmationNotFound, err)
		_, err = f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		assert.NoError(t, err, "o dono ainda pode confirmar")
		assert.Len(t, f.activeAppts(f.b, 5), 0)
	})
	t.Run("repetida não executa de novo", func(t *testing.T) {
		prop := f.mustPropose(f.svc.ProposeSchedule(f.ctx, ana.id, sp(5, 11, 0)))
		_, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		require.NoError(t, err)
		for range 3 {
			_, err = f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
			assert.Same(t, ErrConfirmationUsed, err)
		}
		count := 0
		for _, a := range f.activeAppts(f.a, 5) {
			if a.StartsAt.Equal(sp(5, 11, 0)) {
				count++
			}
		}
		assert.Equal(t, 1, count)
	})
	t.Run("expirada: vale até o instante exato, exclusive", func(t *testing.T) {
		prop := f.mustPropose(f.svc.ProposeSchedule(f.ctx, ana.id, sp(5, 14, 0)))
		f.clock.Set(prop.ExpiresAt) // no instante de expirar
		_, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		assert.Same(t, ErrConfirmationExpired, err)
		f.clock.Set(sp(4, 9, 0))
		_, err = f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		assert.NoError(t, err, "expirada por falha de relógio não consumiu a confirmação")
	})
	t.Run("um instante antes de expirar ainda vale", func(t *testing.T) {
		f.clock.Set(sp(4, 9, 0))
		prop := f.mustPropose(f.svc.ProposeSchedule(f.ctx, ana.id, sp(5, 15, 0)))
		f.clock.Set(prop.ExpiresAt.Add(-time.Nanosecond))
		_, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		assert.NoError(t, err)
	})
}

func TestConfirmRevalidatesBeforeWriting(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, _ := f.enroll(f.a, "Ana Souza")

	t.Run("outro paciente ocupou o horário: sem vazar quem", func(t *testing.T) {
		prop := f.mustPropose(f.svc.ProposeSchedule(f.ctx, ana.id, sp(5, 9, 0)))
		other := f.patient(f.a, "Fulano Reservado", phone())
		f.appt(f.a, other, sp(5, 9, 0))
		_, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		assert.Same(t, ErrSlotUnavailable, err)
		assert.NotContains(t, err.Error(), "Fulano")
		assert.Len(t, f.activeAppts(f.a, 5), 1, "só a do outro")
	})
	t.Run("o horário chegou antes de confirmar", func(t *testing.T) {
		f.clock.Set(sp(4, 9, 25))
		prop := f.mustPropose(f.svc.ProposeSchedule(f.ctx, ana.id, sp(4, 9, 30)))
		f.clock.Set(sp(4, 9, 30)) // dentro dos 10 min de validade, mas o horário já é agora
		_, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		assert.Same(t, ErrSlotUnavailable, err)
		f.clock.Set(sp(4, 9, 0))
	})
	t.Run("a clínica mudou o horário de funcionamento", func(t *testing.T) {
		prop := f.mustPropose(f.svc.ProposeSchedule(f.ctx, ana.id, sp(5, 16, 0)))
		_, err := f.hours.Replace(f.ctx, f.a.clinicID, []clinichours.Range{{Weekday: time.Tuesday, OpensAt: 8 * time.Hour, ClosesAt: 12 * time.Hour}})
		require.NoError(t, err)
		_, err = f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		assert.Same(t, ErrSlotUnavailable, err)
	})
}

func TestCancelHonoursTheNoticeWindow(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, anaID := f.enroll(f.a, "Ana Souza")
	p := f.patientByID(anaID)
	now := f.clock.Now() // 09:00

	tests := []struct {
		name   string
		start  time.Time
		notice int
		want   error
	}{
		{"3 horas antes", now.Add(3 * time.Hour), 120, nil},
		{"2h01 antes", now.Add(2*time.Hour + time.Minute), 120, nil},
		{"exatamente 2h antes", now.Add(2 * time.Hour), 120, nil},
		{"1h59min59s antes", now.Add(2*time.Hour - time.Second), 120, ErrTooLate},
		{"1h antes", now.Add(time.Hour), 120, ErrTooLate},
		{"já começou", now.Add(-time.Minute), 120, ErrTooLate},
		{"antecedência de 30 min: 30 min vale", now.Add(30 * time.Minute), 30, nil},
		{"antecedência de 30 min: 29 min não", now.Add(29 * time.Minute), 30, ErrTooLate},
		{"antecedência zero: 1 min vale", now.Add(time.Minute), 0, nil},
		{"antecedência de 1 dia: 23h59 não", now.Add(24*time.Hour - time.Minute), 1440, ErrTooLate},
	}
	for _, tt := range tests {
		_, err := f.svc.UpdateSettings(f.ctx, f.a.clinicID, Settings{ChangeNoticeMinutes: tt.notice})
		require.NoError(t, err)
		a := f.apptFor(f.a, p, tt.start, tt.start.Add(time.Minute), nil) // 1 min: os casos não se sobrepõem
		prop, err := f.svc.ProposeCancel(f.ctx, ana.id, a.ID)
		if tt.want != nil {
			assert.Same(t, tt.want, err, tt.name)
			continue
		}
		require.NoError(t, err, tt.name)
		res, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		require.NoError(t, err, tt.name)
		assert.Equal(t, appointments.StatusCancelled, res.Appointment.Status, tt.name)
		assert.False(t, res.Appointment.CanChange)
		got := f.getAppt(f.a, a.ID)
		assert.Equal(t, appointments.StatusCancelled, got.Status, tt.name)
		require.NotNil(t, got.CancellationReason)
		assert.Equal(t, cancelReason, *got.CancellationReason)
	}
}

func TestCancelRechecksTheNoticeAtConfirmation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, anaID := f.enroll(f.a, "Ana Souza")
	a := f.appt(f.a, f.patientByID(anaID), sp(4, 11, 0)) // exatamente 2h depois de agora

	prop := f.mustPropose(f.svc.ProposeCancel(f.ctx, ana.id, a.ID))
	f.clock.Set(f.clock.Now().Add(time.Second)) // agora faltam 1h59min59s
	_, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
	assert.Same(t, ErrTooLate, err)
	assert.Equal(t, appointments.StatusScheduled, f.getAppt(f.a, a.ID).Status)
	_, err = f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
	assert.Same(t, ErrConfirmationUsed, err, "a confirmação foi consumida; precisa de proposta nova")
}

func TestCancelAndRescheduleOnlyOwnOpenAppointments(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, _ := f.enroll(f.a, "Ana Souza")
	bia, biaID := f.enroll(f.a, "Bia Lima")
	pb, pbID := f.enroll(f.b, "Paciente B")
	biaAppt := f.appt(f.a, f.patientByID(biaID), sp(5, 9, 0))
	bAppt, err := f.appts.Create(f.ctx, f.b.clinicID, pbID, appointments.Schedule{
		DentistID: f.b.dentist.ID, RoomID: f.b.room.ID, StartsAt: sp(5, 9, 0), EndsAt: sp(5, 9, 30),
	})
	require.NoError(t, err)

	t.Run("consulta de outro paciente da mesma clínica", func(t *testing.T) {
		_, err := f.svc.ProposeCancel(f.ctx, ana.id, biaAppt.ID)
		assert.ErrorIs(t, err, appointments.ErrAppointmentNotFound)
		_, err = f.svc.ProposeReschedule(f.ctx, ana.id, biaAppt.ID, sp(5, 10, 0))
		assert.ErrorIs(t, err, appointments.ErrAppointmentNotFound)
	})
	t.Run("consulta de outra clínica", func(t *testing.T) {
		_, err := f.svc.ProposeCancel(f.ctx, ana.id, bAppt.ID)
		assert.ErrorIs(t, err, appointments.ErrAppointmentNotFound)
		_, err = f.svc.ProposeReschedule(f.ctx, pb.id, biaAppt.ID, sp(5, 10, 0))
		assert.ErrorIs(t, err, appointments.ErrAppointmentNotFound, "e o paciente B não vê a da clínica A")
	})
	t.Run("id que não existe", func(t *testing.T) {
		_, err := f.svc.ProposeCancel(f.ctx, ana.id, uuid.New())
		assert.ErrorIs(t, err, appointments.ErrAppointmentNotFound)
	})
	t.Run("a consulta da Bia continua intacta", func(t *testing.T) {
		assert.Equal(t, appointments.StatusScheduled, f.getAppt(f.a, biaAppt.ID).Status)
		assert.Equal(t, appointments.StatusScheduled, f.getAppt(f.b, bAppt.ID).Status)
		_, err := f.svc.ProposeCancel(f.ctx, bia.id, biaAppt.ID)
		assert.NoError(t, err)
	})
}

func TestCancelAndRescheduleRefuseNonEditableStatuses(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, anaID := f.enroll(f.a, "Ana Souza")
	p := f.patientByID(anaID)
	statuses := []appointments.Status{appointments.StatusCheckedIn, appointments.StatusInTreatment, appointments.StatusNoShow, appointments.StatusCancelled}
	for i, to := range statuses {
		a := f.appt(f.a, p, sp(5, 8+i, 0))
		path := map[appointments.Status][]appointments.Status{
			appointments.StatusCheckedIn:   {appointments.StatusCheckedIn},
			appointments.StatusInTreatment: {appointments.StatusCheckedIn, appointments.StatusInTreatment},
			appointments.StatusNoShow:      {appointments.StatusNoShow},
			appointments.StatusCancelled:   {appointments.StatusCancelled},
		}[to]
		for _, st := range path {
			_, err := f.appts.SetStatus(f.ctx, f.a.clinicID, f.a.dentist.ID, a.ID, st, nil, nil, nil, nil)
			require.NoError(t, err)
		}
		_, err := f.svc.ProposeCancel(f.ctx, ana.id, a.ID)
		assert.Same(t, ErrNotChangeable, err, string(to))
		_, err = f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(6, 9, 0))
		assert.Same(t, ErrNotChangeable, err, string(to))
	}
}

func TestStatusChangedAfterProposalBlocksConfirmation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, anaID := f.enroll(f.a, "Ana Souza")
	a := f.appt(f.a, f.patientByID(anaID), sp(5, 9, 0))

	cancel := f.mustPropose(f.svc.ProposeCancel(f.ctx, ana.id, a.ID))
	_, err := f.appts.SetStatus(f.ctx, f.a.clinicID, f.a.dentist.ID, a.ID, appointments.StatusCheckedIn, nil, nil, nil, nil)
	require.NoError(t, err)
	_, err = f.svc.Confirm(f.ctx, ana.id, cancel.ConfirmationID)
	assert.Same(t, ErrNotChangeable, err)
	assert.Equal(t, appointments.StatusCheckedIn, f.getAppt(f.a, a.ID).Status, "a recepção já recebeu o paciente: não cancela")
}

func TestRescheduleMovesKeepingDentistAndReason(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, anaID := f.enroll(f.a, "Ana Souza")
	reason := "retorno da limpeza"
	a := f.apptFor(f.a, f.patientByID(anaID), sp(5, 9, 0), sp(5, 9, 30), &reason)

	prop := f.mustPropose(f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(6, 14, 0)))
	assert.Equal(t, OpReschedule, prop.Operation)
	require.NotNil(t, prop.Appointment)
	assert.Equal(t, a.ID, prop.Appointment.ID)
	assert.Equal(t, "Remarcar a consulta com "+f.a.dentist.Name+" de terça-feira, 05/03/2030 às 09:00 para quarta-feira, 06/03/2030 às 14:00.", prop.Summary)
	assert.True(t, f.getAppt(f.a, a.ID).StartsAt.Equal(sp(5, 9, 0)), "nada muda antes de confirmar")

	res, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
	require.NoError(t, err)
	assert.Equal(t, a.ID, res.Appointment.ID)
	got := f.getAppt(f.a, a.ID)
	assert.True(t, got.StartsAt.Equal(sp(6, 14, 0)))
	assert.True(t, got.EndsAt.Equal(sp(6, 14, 30)))
	assert.Equal(t, f.a.dentist.ID, got.DentistID)
	assert.Equal(t, appointments.StatusScheduled, got.Status)
	require.NotNil(t, got.Reason)
	assert.Equal(t, reason, *got.Reason)
}

func TestRescheduleValidations(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, anaID := f.enroll(f.a, "Ana Souza")
	p := f.patientByID(anaID)
	a := f.appt(f.a, p, sp(5, 9, 0))

	_, err := f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(5, 9, 0))
	assert.Same(t, ErrSameSlot, err)
	_, err = f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(5, 9, 15))
	assert.Same(t, ErrSlotUnavailable, err, "fora da grade")

	other := f.patient(f.a, "Outro", phone())
	f.appt(f.a, other, sp(6, 9, 0))
	_, err = f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(6, 9, 0))
	assert.Same(t, ErrSlotUnavailable, err, "horário ocupado")

	// Mesmo dentista e sala ocupados por ela mesma não contam: dá para deslocar 30 min.
	prop, err := f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(5, 9, 30))
	require.NoError(t, err)
	_, err = f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
	assert.NoError(t, err)

	// Outra consulta dela no horário de destino.
	f.addDentist(f.a)
	f.addRoom(f.a, "Sala 2")
	f.apptFor(f.a, p, sp(6, 15, 0), sp(6, 15, 30), nil)
	_, err = f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(6, 15, 0))
	assert.Same(t, ErrPatientBusy, err)

	t.Run("prazo vale também para remarcar", func(t *testing.T) {
		soon := f.appt(f.a, p, sp(4, 10, 59))
		_, err := f.svc.ProposeReschedule(f.ctx, ana.id, soon.ID, sp(7, 9, 0))
		assert.Same(t, ErrTooLate, err)
	})
}

func TestRescheduleRevalidatesAtConfirmation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, anaID := f.enroll(f.a, "Ana Souza")
	a := f.appt(f.a, f.patientByID(anaID), sp(5, 9, 0))

	t.Run("destino ocupado depois da proposta", func(t *testing.T) {
		prop := f.mustPropose(f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(6, 9, 0)))
		other := f.patient(f.a, "Fulano Reservado", phone())
		f.appt(f.a, other, sp(6, 9, 0))
		_, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		assert.Same(t, ErrSlotUnavailable, err)
		assert.True(t, f.getAppt(f.a, a.ID).StartsAt.Equal(sp(5, 9, 0)), "a consulta original fica onde estava")
	})
	t.Run("prazo vencido depois da proposta", func(t *testing.T) {
		f.clock.Set(sp(5, 7, 0)) // exatamente 2h antes das 09:00
		prop := f.mustPropose(f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(6, 10, 0)))
		f.clock.Set(sp(5, 7, 0).Add(time.Second))
		_, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		assert.Same(t, ErrTooLate, err)
		assert.True(t, f.getAppt(f.a, a.ID).StartsAt.Equal(sp(5, 9, 0)))
		f.clock.Set(sp(4, 9, 0))
	})
	t.Run("dentista da consulta foi trocado pela recepção", func(t *testing.T) {
		prop := f.mustPropose(f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(6, 11, 0)))
		second := f.addDentist(f.a)
		_, err := f.appts.Update(f.ctx, f.a.clinicID, a.ID, appointments.Schedule{
			DentistID: second.ID, RoomID: f.a.room.ID, StartsAt: sp(5, 9, 0), EndsAt: sp(5, 9, 30),
		})
		require.NoError(t, err)
		_, err = f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID)
		assert.Same(t, ErrChangedMeanwhile, err)
		assert.Equal(t, second.ID, f.getAppt(f.a, a.ID).DentistID)
	})
}

func TestEveryNewOperationErrorIsADomainError(t *testing.T) {
	t.Parallel()
	for _, e := range []*httpx.Error{
		ErrUnknownDestination, ErrDestinationTaken, ErrSlotUnavailable, ErrPatientBusy, ErrSameSlot, ErrNotChangeable,
		ErrTooLate, ErrChangedMeanwhile, ErrNoUpcoming, ErrConfirmationNotFound, ErrConfirmationExpired, ErrConfirmationUsed,
	} {
		assert.NotEmpty(t, e.Message)
		assert.Contains(t, []int{404, 409}, e.Status)
	}
}
