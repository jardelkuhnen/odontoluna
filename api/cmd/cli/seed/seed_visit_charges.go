package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/treatmentplans"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
	"github.com/jardelkuhnen/odontoluna/api/internal/visitcharges"
)

// demoVisitPayment é o pagamento de uma cobrança de manutenção; a posição é
// a da cobrança da mais antiga (0) à mais nova. percent é a parte do valor,
// em centésimos de por cento.
type demoVisitPayment struct {
	charge       int
	method       payments.Method
	installments int32 // só crédito
	percent      int64
}

// Seis cobranças de manutenção (seed_plans.go): as quatro mais antigas
// pagas (Pix e cartão), a quinta com pagamento parcial e a sexta, a única
// de depois do reajuste (R$ 220,00), em aberto.
var demoVisitPayments = []demoVisitPayment{
	{charge: 0, method: payments.MethodPix, percent: 10000},
	{charge: 1, method: payments.MethodCreditCard, installments: 2, percent: 10000},
	{charge: 2, method: payments.MethodPix, percent: 10000},
	{charge: 3, method: payments.MethodDebitCard, percent: 10000},
	{charge: 4, method: payments.MethodPix, percent: 5000},
}

// seedVisitPayments paga as cobranças de manutenção do paciente ortodôntico,
// pelo service (mesmas regras da API). Cobrança que já tem pagamento é
// pulada, então rodar de novo não duplica nada.
func seedVisitPayments(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time) error {
	q := db.New(pool)
	patientsSvc := patients.NewService(patients.NewRepository(q))
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	usersSvc := users.NewService(pool, users.NewRepository(q))
	quotesSvc := quotes.NewService(pool, quotes.NewRepository(q), patientsSvc, proceduresSvc, usersSvc)
	chargesSvc := visitcharges.NewService(pool, visitcharges.NewRepository(q), patientsSvc)
	svc := payments.NewService(pool, payments.NewRepository(q), quotesSvc, patientsSvc, chargesSvc)

	reception, err := q.GetUserByEmail(ctx, demoUsers[2].email)
	if err != nil {
		return fmt.Errorf("get demo reception: %w", err)
	}
	patientID, err := patientIDByCPF(ctx, patientsSvc, clinicID, demoPatients[orthoPatient])
	if err != nil {
		return err
	}
	list, err := chargesSvc.ListByPatient(ctx, clinicID, patientID)
	if err != nil {
		return fmt.Errorf("list visit charges: %w", err)
	}
	// A listagem vem da mais nova para a mais antiga; o seed segue a ordem inversa.
	charges := make([]visitcharges.Charge, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		charges = append(charges, list[i])
	}
	for i, dp := range demoVisitPayments {
		if dp.charge >= len(charges) {
			return fmt.Errorf("demo visit payment %d: charge %d not found", i, dp.charge)
		}
		c := charges[dp.charge]
		if c.PaidCents > 0 {
			continue
		}
		in := payments.Input{
			VisitChargeID: &c.ID, Method: dp.method, AmountCents: c.AmountCents.Percent(dp.percent),
			PaidAt: c.ChargeDate,
		}
		if dp.installments > 0 {
			in.Installments = &dp.installments
		}
		if _, err := svc.Pay(ctx, clinicID, reception.ID, in); err != nil {
			return fmt.Errorf("pay demo visit charge %d: %w", dp.charge, err)
		}
	}
	return nil
}

// backfillVisitCharges cria a cobrança das sessões de manutenção do paciente
// ortodôntico demo que ainda não têm uma, num banco semeado antes de as
// cobranças existirem. O valor é o preço vigente no dia da sessão, como na
// geração normal. Só acrescenta: sessão que já tem cobrança (em qualquer
// status, inclusive cancelada) é pulada, e nada existente é alterado ou apagado.
// Só vale para consulta concluída, que é quando a cobrança nasce.
//
// O plano é lido com a data da sessão: o preço vigente nesse dia é o de
// priceForSession.
func backfillVisitCharges(ctx context.Context, q *db.Queries, clinicID uuid.UUID,
	patientsSvc *patients.Service, plansSvc *treatmentplans.Service, chargesSvc *visitcharges.Service,
) error {
	patientID, err := patientIDByCPF(ctx, patientsSvc, clinicID, demoPatients[orthoPatient])
	if err != nil {
		return err
	}
	existing, err := chargesSvc.ListByPatient(ctx, clinicID, patientID)
	if err != nil {
		return fmt.Errorf("list visit charges: %w", err)
	}
	charged := map[uuid.UUID]bool{}
	for _, c := range existing {
		if c.SessionID != nil {
			charged[*c.SessionID] = true
		}
	}
	plans, _, err := plansSvc.List(ctx, clinicID, treatmentplans.ListFilter{
		PatientID: &patientID, Page: httpx.Pagination{Page: 1, PageSize: 100},
	})
	if err != nil {
		return fmt.Errorf("list plans: %w", err)
	}
	apptRepo := appointments.NewRepository(q)
	for _, p := range plans {
		sessions, err := plansSvc.Sessions(ctx, clinicID, p.ID, nil)
		if err != nil {
			return fmt.Errorf("list sessions: %w", err)
		}
		for _, sess := range sessions {
			if charged[sess.ID] {
				continue
			}
			appt, err := apptRepo.Get(ctx, clinicID, sess.AppointmentID)
			if err != nil {
				return fmt.Errorf("get appointment of session: %w", err)
			}
			if appt.Status != appointments.StatusCompleted {
				continue
			}
			day := validUntil(sess.PerformedAt, 0)
			full, err := plansSvc.Get(ctx, clinicID, p.ID, day)
			if err != nil {
				return fmt.Errorf("get plan: %w", err)
			}
			for _, it := range full.Items {
				if it.ID != sess.ItemID || it.Type != treatmentplans.ItemMaintenance {
					continue
				}
				err := chargesSvc.Create(ctx, q, clinicID, visitcharges.NewCharge{
					Kind: visitcharges.KindMaintenance, PatientID: p.PatientID, PlanID: &p.ID, ItemID: &it.ID, SessionID: &sess.ID,
					ProcedureID: it.ProcedureID, AppointmentID: sess.AppointmentID, AmountCents: priceForSession(it), ChargeDate: day,
				})
				if err != nil {
					return fmt.Errorf("backfill visit charge: %w", err)
				}
			}
		}
	}
	return nil
}

// priceForSession é o valor da manutenção na data da sessão. Um banco
// semeado por versão antiga tem o primeiro preço começando no dia do seed,
// depois das sessões já feitas; sem preço vigente nesse dia, vale o primeiro
// (o mais antigo), que é o que o plano cobrava desde o início.
func priceForSession(it treatmentplans.Item) br.Cents {
	if it.CurrentPriceCents > 0 || len(it.Prices) == 0 {
		return it.CurrentPriceCents
	}
	return it.Prices[0].PriceCents
}

// demoStandalonePatient é o paciente da consulta avulsa demo cobrada.
const demoStandalonePatient = 0

// seedStandaloneCharges cria uma consulta avulsa já concluída, uma semana
// atrás, com uma limpeza lançada: concluir pelo service gera a cobrança em
// aberto pelo preço do catálogo (o hook de status faz o mesmo na API). O
// paciente que já tem cobrança de procedimento é pulado, então rodar de novo
// não duplica nada.
func seedStandaloneCharges(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time) error {
	q := db.New(pool)
	patientsSvc := patients.NewService(patients.NewRepository(q))
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	usersSvc := users.NewService(pool, users.NewRepository(q))
	roomsSvc := rooms.NewService(rooms.NewRepository(q))
	invSvc := inventory.NewService(pool, inventory.NewRepository(q), proceduresSvc)
	apptSvc := appointments.NewService(pool, appointments.NewRepository(q), patientsSvc, roomsSvc, usersSvc, proceduresSvc, invSvc)
	chargesSvc := visitcharges.NewService(pool, visitcharges.NewRepository(q), patientsSvc)
	apptSvc.OnStatus(chargesSvc.AppointmentStatusChanged)

	patientID, err := patientIDByCPF(ctx, patientsSvc, clinicID, demoPatients[demoStandalonePatient])
	if err != nil {
		return err
	}
	have, err := chargesSvc.ListByPatient(ctx, clinicID, patientID)
	if err != nil {
		return fmt.Errorf("list visit charges: %w", err)
	}
	for _, c := range have {
		if c.Kind == visitcharges.KindProcedure {
			return nil
		}
	}
	dentist, err := q.GetUserByEmail(ctx, demoUsers[1].email)
	if err != nil {
		return fmt.Errorf("get demo dentist: %w", err)
	}
	rs, err := seedRooms(ctx, roomsSvc, clinicID)
	if err != nil {
		return err
	}
	procID, err := procedureIDByCode(ctx, proceduresSvc, clinicID, "PREV-CLEAN", map[string]uuid.UUID{})
	if err != nil {
		return err
	}
	start := weekdayAt(now.AddDate(0, 0, -7), 15)
	reason := "Limpeza e profilaxia"
	appt, err := apptSvc.Create(ctx, clinicID, patientID, appointments.Schedule{
		DentistID: dentist.ID, RoomID: rs[0].ID, StartsAt: start.UTC(), EndsAt: start.Add(30 * time.Minute).UTC(), Reason: &reason,
	})
	if err != nil {
		return fmt.Errorf("create standalone appointment: %w", err)
	}
	path := statusPath(appointments.StatusCompleted)
	for _, s := range path[:len(path)-1] {
		if _, err := apptSvc.SetStatus(ctx, clinicID, dentist.ID, appt.ID, s, nil, nil, nil, nil); err != nil {
			return fmt.Errorf("set %s on standalone appointment: %w", s, err)
		}
	}
	entries := []appointments.ProcedureEntry{{ProcedureID: procID, Quantity: 1}}
	if _, err := apptSvc.ReplaceProcedures(ctx, clinicID, dentist.ID, appt.ID, entries); err != nil {
		return fmt.Errorf("record standalone procedures: %w", err)
	}
	if _, err := apptSvc.SetStatus(ctx, clinicID, dentist.ID, appt.ID, appointments.StatusCompleted, nil, nil, nil, nil); err != nil {
		return fmt.Errorf("complete standalone appointment: %w", err)
	}
	return nil
}
