//go:build integration

package selfschedule

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
)

// race dispara as funções ao mesmo tempo e devolve o erro de cada uma.
func race(fns ...func() error) []error {
	start := make(chan struct{})
	errs := make([]error, len(fns))
	var wg sync.WaitGroup
	for i, fn := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn()
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

func countNil(errs []error) int {
	n := 0
	for _, e := range errs {
		if e == nil {
			n++
		}
	}
	return n
}

// A mesma confirmação, enviada várias vezes ao mesmo tempo (reentrega do
// webhook, duplo toque), executa uma única vez.
func TestSameConfirmationRunsOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, _ := f.enroll(f.a, "Ana Souza")
	prop := f.mustPropose(f.svc.ProposeSchedule(f.ctx, ana.id, sp(5, 9, 0)))

	fns := make([]func() error, 10)
	for i := range fns {
		fns[i] = func() error { _, err := f.svc.Confirm(f.ctx, ana.id, prop.ConfirmationID); return err }
	}
	errs := race(fns...)

	assert.Equal(t, 1, countNil(errs), "exatamente uma execução: %v", errs)
	for _, err := range errs {
		if err != nil {
			assert.Same(t, ErrConfirmationUsed, err)
		}
	}
	assert.Len(t, f.activeAppts(f.a, 5), 1)
}

// Vários pacientes confirmam o mesmo horário ao mesmo tempo: o banco deixa
// um só; os outros recebem "horário indisponível", sem detalhe de quem ganhou.
func TestPatientsRacingForTheSameSlot(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const n = 6
	props := make([]Proposal, n)
	ids := make([]Identity, n)
	for i := range n {
		c, _ := f.enroll(f.a, fmt.Sprintf("Paciente %d Teste", i))
		ids[i] = c.id
		props[i] = f.mustPropose(f.svc.ProposeSchedule(f.ctx, c.id, sp(5, 9, 0)))
	}

	fns := make([]func() error, n)
	for i := range fns {
		fns[i] = func() error { _, err := f.svc.Confirm(f.ctx, ids[i], props[i].ConfirmationID); return err }
	}
	errs := race(fns...)

	assert.Equal(t, 1, countNil(errs), "só um ganha: %v", errs)
	for _, err := range errs {
		if err != nil {
			assert.Same(t, ErrSlotUnavailable, err)
		}
	}
	assert.Len(t, f.activeAppts(f.a, 5), 1)
}

// A confirmação vale para o dentista e a sala que o paciente viu. Mesmo com
// outro dentista e outra sala livres, ela não troca de dentista em silêncio:
// quem perde a corrida recebe uma proposta nova.
func TestRacingDoesNotSwapTheDentistSilently(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.addDentist(f.a)
	f.addRoom(f.a, "Sala 2")
	const n = 3
	props := make([]Proposal, n)
	ids := make([]Identity, n)
	for i := range n {
		c, _ := f.enroll(f.a, fmt.Sprintf("Paciente %d Teste", i))
		ids[i] = c.id
		props[i] = f.mustPropose(f.svc.ProposeSchedule(f.ctx, c.id, sp(5, 9, 0)))
	}
	fns := make([]func() error, n)
	for i := range fns {
		fns[i] = func() error { _, err := f.svc.Confirm(f.ctx, ids[i], props[i].ConfirmationID); return err }
	}
	errs := race(fns...)
	assert.Equal(t, 1, countNil(errs), "%v", errs)
	assert.Len(t, f.activeAppts(f.a, 5), 1)
}

// Cancelar e remarcar a mesma consulta ao mesmo tempo: nunca sobra uma
// consulta ativa no horário novo.
func TestCancelRacingReschedule(t *testing.T) {
	t.Parallel()
	for i := range 5 {
		t.Run(fmt.Sprintf("rodada %d", i), func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			ana, anaID := f.enroll(f.a, "Ana Souza")
			a := f.appt(f.a, f.patientByID(anaID), sp(5, 9, 0))
			cancel := f.mustPropose(f.svc.ProposeCancel(f.ctx, ana.id, a.ID))
			move := f.mustPropose(f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(6, 9, 0)))

			errs := race(
				func() error { _, err := f.svc.Confirm(f.ctx, ana.id, cancel.ConfirmationID); return err },
				func() error { _, err := f.svc.Confirm(f.ctx, ana.id, move.ConfirmationID); return err },
			)

			assert.NoError(t, errs[0], "o cancelamento sempre vale: antes ou depois da remarcação")
			if errs[1] != nil {
				assert.Contains(t, []error{ErrNotChangeable, ErrChangedMeanwhile}, errs[1])
			}
			assert.Equal(t, appointments.StatusCancelled, f.getAppt(f.a, a.ID).Status)
			assert.Empty(t, f.activeAppts(f.a, 5))
			assert.Empty(t, f.activeAppts(f.a, 6), "nenhuma consulta ativa ficou para trás")
		})
	}
}

// A recepção faz o check-in enquanto o paciente confirma o cancelamento: o
// resultado é um dos dois, nunca um cancelamento por cima do atendimento.
func TestCancelRacingReceptionCheckIn(t *testing.T) {
	t.Parallel()
	for i := range 8 {
		t.Run(fmt.Sprintf("rodada %d", i), func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			ana, anaID := f.enroll(f.a, "Ana Souza")
			a := f.appt(f.a, f.patientByID(anaID), sp(5, 9, 0))
			cancel := f.mustPropose(f.svc.ProposeCancel(f.ctx, ana.id, a.ID))

			var cancelErr error
			race(
				func() error { _, cancelErr = f.svc.Confirm(f.ctx, ana.id, cancel.ConfirmationID); return nil },
				func() error {
					_, err := f.appts.SetStatus(f.ctx, f.a.clinicID, f.a.dentist.ID, a.ID, appointments.StatusCheckedIn, nil, nil, nil, nil)
					return err
				},
			)

			got := f.getAppt(f.a, a.ID)
			if cancelErr == nil {
				assert.Equal(t, appointments.StatusCancelled, got.Status, "cancelou: nada de check-in por cima")
				return
			}
			assert.Contains(t, []error{ErrNotChangeable, ErrChangedMeanwhile}, cancelErr)
			assert.Equal(t, appointments.StatusCheckedIn, got.Status, "não cancelou: o check-in ficou")
		})
	}
}

// Remarcações simultâneas de dois pacientes para o mesmo destino: uma só.
func TestReschedulesRacingForTheSameSlot(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ana, anaID := f.enroll(f.a, "Ana Souza")
	bia, biaID := f.enroll(f.a, "Bia Lima")
	a := f.appt(f.a, f.patientByID(anaID), sp(5, 9, 0))
	b := f.appt(f.a, f.patientByID(biaID), sp(5, 10, 0))
	pa := f.mustPropose(f.svc.ProposeReschedule(f.ctx, ana.id, a.ID, sp(6, 9, 0)))
	pb := f.mustPropose(f.svc.ProposeReschedule(f.ctx, bia.id, b.ID, sp(6, 9, 0)))

	errs := race(
		func() error { _, err := f.svc.Confirm(f.ctx, ana.id, pa.ConfirmationID); return err },
		func() error { _, err := f.svc.Confirm(f.ctx, bia.id, pb.ConfirmationID); return err },
	)

	require.Equal(t, 1, countNil(errs), "%v", errs)
	for _, err := range errs {
		if err != nil {
			assert.Same(t, ErrSlotUnavailable, err)
		}
	}
	assert.Len(t, f.activeAppts(f.a, 6), 1)
	assert.Len(t, f.activeAppts(f.a, 5), 1, "quem perdeu continua no horário antigo")
}
