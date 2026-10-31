package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

// demoQuoteItem é um item pelo código do catálogo padrão; o preço vem do
// catálogo, como numa criação pela API.
type demoQuoteItem struct {
	code     string
	tooth    string // FDI; vazio = sem dente
	quantity int32
	discount br.Cents
}

// demoQuote é um orçamento demo. status é o estado final; os estados
// intermediários saem das ações do service (quoteActions).
type demoQuote struct {
	patient   int // índice em demoPatients
	items     []demoQuoteItem
	discount  br.Cents
	notes     string
	status    quotes.Status
	validDays int    // validade em dias a partir de "agora"; negativo = vencido
	reason    string // motivo da recusa, só para rejected
}

// Um orçamento por situação comum de uma clínica (inspirado nos de
// backend/app/seeds/demo_data.py do DentalPin): 3 rascunhos, 2 apresentados
// (um já vencido), 3 aceitos e 2 recusados.
var demoQuotes = []demoQuote{
	{patient: 2, status: quotes.StatusAccepted, validDays: 30, notes: "Plano ortodôntico em 24 meses.",
		items:    []demoQuoteItem{{code: "DX-STUDY", quantity: 1}, {code: "ORTO-CERAM", quantity: 1}, {code: "ORTO-REVIEW", quantity: 24}},
		discount: 300 * 100},
	{patient: 3, status: quotes.StatusAccepted, validDays: 15,
		items: []demoQuoteItem{{code: "REST-COMP", tooth: "36", quantity: 2}, {code: "REST-COMP", tooth: "37", quantity: 1}}},
	{patient: 4, status: quotes.StatusAccepted, validDays: 20, notes: "Canal seguido de coroa.",
		items:    []demoQuoteItem{{code: "ENDO-MULTI", tooth: "46", quantity: 1}, {code: "ENDO-POST-FIBER", tooth: "46", quantity: 1}, {code: "PROT-CROWN-POST-ENDO", tooth: "46", quantity: 1}},
		discount: 200 * 100},
	{patient: 6, status: quotes.StatusPresented, validDays: 10,
		items: []demoQuoteItem{{code: "PREV-CLEAN", quantity: 1}, {code: "EST-BLAN-CLIN", quantity: 1}}},
	{patient: 9, status: quotes.StatusPresented, validDays: -5, notes: "Orçamento apresentado há mais de um mês.",
		items: []demoQuoteItem{{code: "PERIO-RAR", tooth: "16", quantity: 1}, {code: "PERIO-RAR", tooth: "26", quantity: 1}, {code: "PERIO-MAINT", quantity: 1}}},
	{patient: 13, status: quotes.StatusRejected, validDays: 30, reason: "Paciente achou o valor alto e vai buscar outra opinião.",
		items: []demoQuoteItem{{code: "REST-VEN-PORC", tooth: "11", quantity: 1}, {code: "REST-VEN-PORC", tooth: "21", quantity: 1}}},
	{patient: 11, status: quotes.StatusRejected, validDays: 30, reason: "Prefere adiar a extração para o próximo semestre.",
		items: []demoQuoteItem{{code: "SURG-EXT-3MOLAR", tooth: "38", quantity: 1}, {code: "SURG-EXT-3MOLAR", tooth: "48", quantity: 1}}},
	{patient: 10, status: quotes.StatusDraft, validDays: 30,
		items: []demoQuoteItem{{code: "REST-COMP", tooth: "26", quantity: 3}}},
	{patient: 7, status: quotes.StatusDraft, validDays: 30, notes: "Aguardando moldagem da placa.",
		items: []demoQuoteItem{{code: "REST-SPLINT-OCC", quantity: 1}}},
	{patient: 14, status: quotes.StatusDraft, validDays: 30,
		items: []demoQuoteItem{{code: "PREV-CLEAN-PED", quantity: 1}, {code: "PREV-SEAL", tooth: "16", quantity: 1}, {code: "PREV-SEAL", tooth: "26", quantity: 1}}},
}

// quoteActions são as ações, em ordem, que levam um rascunho ao estado
// final pelas transições do service.
func quoteActions(to quotes.Status) []quotes.Action {
	switch to {
	case quotes.StatusPresented:
		return []quotes.Action{quotes.ActionPresent}
	case quotes.StatusAccepted:
		return []quotes.Action{quotes.ActionPresent, quotes.ActionAccept}
	case quotes.StatusRejected:
		return []quotes.Action{quotes.ActionPresent, quotes.ActionReject}
	}
	return nil
}

// validUntil é a data de validade (meia-noite UTC, como a API grava uma
// data sem hora), `days` dias depois do dia local de now.
func validUntil(now time.Time, days int) time.Time {
	y, m, d := now.In(br.SaoPaulo).Date()
	return time.Date(y, m, d+days, 0, 0, 0, 0, time.UTC)
}

// seedQuotes grava os orçamentos demo. Usa o pool, não a transação do
// seed: o service de orçamentos abre a sua, então os pacientes e o catálogo
// já precisam estar gravados. Se a clínica já tem orçamentos, não faz nada.
func seedQuotes(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time) error {
	q := db.New(pool)
	patientsSvc := patients.NewService(patients.NewRepository(q))
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	usersSvc := users.NewService(pool, users.NewRepository(q))
	svc := quotes.NewService(pool, quotes.NewRepository(q), patientsSvc, proceduresSvc, usersSvc)

	have, _, err := svc.List(ctx, clinicID, quotes.ListFilter{Page: httpx.Pagination{Page: 1, PageSize: 1}})
	if err != nil {
		return fmt.Errorf("list quotes: %w", err)
	}
	if len(have) > 0 {
		return nil
	}
	dentist, err := q.GetUserByEmail(ctx, demoUsers[1].email)
	if err != nil {
		return fmt.Errorf("get demo dentist: %w", err)
	}

	catalog := map[string]uuid.UUID{}
	for i, dq := range demoQuotes {
		patientID, err := patientIDByCPF(ctx, patientsSvc, clinicID, demoPatients[dq.patient])
		if err != nil {
			return err
		}
		valid := validUntil(now, dq.validDays)
		data := quotes.Data{PatientID: patientID, DentistID: dentist.ID, ValidUntil: &valid, DiscountCents: dq.discount}
		if dq.notes != "" {
			data.Notes = &dq.notes
		}
		for _, it := range dq.items {
			id, err := procedureIDByCode(ctx, proceduresSvc, clinicID, it.code, catalog)
			if err != nil {
				return err
			}
			item := quotes.ItemData{ProcedureID: id, Quantity: it.quantity, DiscountCents: it.discount}
			if it.tooth != "" {
				item.Tooth = &it.tooth
			}
			data.Items = append(data.Items, item)
		}
		created, err := svc.Create(ctx, clinicID, data)
		if err != nil {
			return fmt.Errorf("create demo quote %d: %w", i, err)
		}
		for _, a := range quoteActions(dq.status) {
			if _, err := svc.Transition(ctx, clinicID, created.ID, a, dq.reason, now); err != nil {
				return fmt.Errorf("%s demo quote %d: %w", a, i, err)
			}
		}
	}
	return nil
}

// procedureIDByCode acha o procedimento ativo pelo código; cache guarda os
// já achados.
func procedureIDByCode(ctx context.Context, svc *procedures.Service, clinicID uuid.UUID, code string, cache map[string]uuid.UUID) (uuid.UUID, error) {
	if id, ok := cache[code]; ok {
		return id, nil
	}
	found, _, err := svc.List(ctx, clinicID, procedures.ListFilter{Query: code, Page: httpx.Pagination{Page: 1, PageSize: 100}})
	if err != nil {
		return uuid.Nil, fmt.Errorf("find procedure %s: %w", code, err)
	}
	for _, p := range found {
		if p.Code != nil && *p.Code == code {
			cache[code] = p.ID
			return p.ID, nil
		}
	}
	return uuid.Nil, fmt.Errorf("demo procedure %s not found", code)
}
