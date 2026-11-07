package assist

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

const (
	// leaseGrace é a folga do prazo da reserva sobre MaxDuration: cobre a
	// finalização (Commit ou Release) depois que o contexto da mensagem venceu.
	leaseGrace = 15 * time.Second
	// finalizeTimeout limita Commit e Release, que rodam com contexto
	// destacado do cancelamento da mensagem.
	finalizeTimeout = 5 * time.Second
	// A espera por uma conversa ocupada cresce de reserveWaitMin a reserveWaitMax.
	reserveWaitMin = 20 * time.Millisecond
	reserveWaitMax = 250 * time.Millisecond
)

// errIdentityChanged: depois da resposta do modelo, o telefone já não
// resolve para o mesmo paciente. Nenhuma chamada do modelo é executada.
var errIdentityChanged = errors.New("assist: identity changed")

// leaseTTL é quanto dura a reserva: o pior processamento legítimo (o
// contexto da mensagem é limitado por MaxDuration) mais a finalização.
func leaseTTL(maxDuration time.Duration) time.Duration {
	return maxDuration + leaseGrace
}

// reserveBackoff é a espera antes da tentativa n (0, 1, 2…) de reservar uma
// conversa ocupada: dobra a cada tentativa, entre reserveWaitMin e reserveWaitMax.
func reserveBackoff(attempt int) time.Duration {
	d := reserveWaitMin
	for i := 0; i < attempt && d < reserveWaitMax; i++ {
		d *= 2
	}
	if d > reserveWaitMax {
		return reserveWaitMax
	}
	return d
}

// sameIdentity: o telefone continua sendo o mesmo paciente da mesma clínica.
func sameIdentity(clinicA, patientA, clinicB, patientB uuid.UUID) bool {
	return readyIDs(clinicA, patientA) && clinicA == clinicB && patientA == patientB
}

// checks são as revalidações que o processamento faz fora do banco antes de
// agir. Nil, ou campo nil, não revalida (testes de unidade sem banco).
type checks struct {
	// lease confere que a reserva ainda é desta execução e a estende.
	lease func(ctx context.Context) error
	// identity confere que o telefone ainda resolve para o mesmo paciente.
	identity func(ctx context.Context, id selfschedule.Identity) error
}

func (c *checks) checkLease(ctx context.Context) error {
	if c == nil || c.lease == nil {
		return nil
	}
	return c.lease(ctx)
}

func (c *checks) checkIdentity(ctx context.Context, id selfschedule.Identity) error {
	if c == nil || c.identity == nil {
		return nil
	}
	return c.identity(ctx, id)
}

// reserve espera, sem conexão nem transação, a conversa ficar livre. Estourou
// o contexto da mensagem: ErrSessionBusy, nada aplicado.
func (o *Orchestrator) reserve(ctx context.Context, key SessionKey) (*Reservation, *session, error) {
	ttl := leaseTTL(o.limits.MaxDuration)
	for attempt := 0; ; attempt++ {
		rv, sess, err := o.repo.Reserve(ctx, key, o.now(), ttl)
		if !errors.Is(err, ErrSessionBusy) {
			return rv, sess, err
		}
		timer := time.NewTimer(reserveBackoff(attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, nil, ErrSessionBusy
		case <-timer.C:
		}
	}
}

// finalizeCtx destaca a finalização do cancelamento e do timeout da mensagem:
// a reserva não fica presa e a resposta já calculada é gravada.
func finalizeCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), finalizeTimeout)
}

// checksFor monta as revalidações de uma mensagem reservada.
func (o *Orchestrator) checksFor(rv *Reservation, turn Turn, hint string) *checks {
	return &checks{
		lease: func(ctx context.Context) error {
			return rv.Renew(ctx, o.now(), leaseTTL(o.limits.MaxDuration))
		},
		identity: func(ctx context.Context, id selfschedule.Identity) error {
			res, err := o.schedule.Resolve(ctx, turn.Channel, turn.Destination, turn.SenderPhone, hint)
			if err != nil {
				return err
			}
			if res.Outcome != selfschedule.Identified ||
				!sameIdentity(id.ClinicID(), id.PatientID(), res.Identity.ClinicID(), res.Identity.PatientID()) {
				return errIdentityChanged
			}
			return nil
		},
	}
}
