package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/payables"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// demoPayable é uma conta a pagar demo. dueDays é o vencimento em dias a
// partir de hoje (negativo = já passou); paid manda pagar a conta pelo
// service logo depois de criá-la, e o vencimento da paga fica dentro do mês
// corrente (dueDate), para contar em "pagas no mês".
type demoPayable struct {
	description string
	supplier    string
	category    string
	cents       br.Cents
	dueDays     int
	method      string
	recurrence  string
	paid        bool
}

// O cenário de contas a pagar do demo (GET /payables, JBK-129), com datas
// relativas ao dia do seed: 1 vencida, 1 que vence hoje, 5 a vencer e 3 pagas
// no mês, nas seis categorias do protótipo mais "outras". A baixa de uma conta
// mensal cria a do mês seguinte (mesma transação, como na API), então as
// duas pagas mensais somam 2 das 5 a vencer; as outras 3 são criadas em aberto.
var demoPayables = []demoPayable{
	{description: "Conta de energia elétrica", supplier: "Companhia de Energia", category: payables.CategoryUtilities,
		cents: 128_640, dueDays: -6, method: payables.MethodBoleto, recurrence: payables.RecurrenceMonthly},
	{description: "Folha de pagamento da equipe", category: payables.CategoryPayroll,
		cents: 1_850_000, dueDays: 0, method: payables.MethodBankTransfer, recurrence: payables.RecurrenceMonthly},
	{description: "Aluguel da clínica", supplier: "Imobiliária Central", category: payables.CategoryRent,
		cents: 420_000, dueDays: 4, method: payables.MethodBoleto, recurrence: payables.RecurrenceMonthly},
	{description: "Simples Nacional (DAS)", supplier: "Receita Federal", category: payables.CategoryTaxes,
		cents: 215_000, dueDays: 9, method: payables.MethodBoleto, recurrence: payables.RecurrenceMonthly},
	{description: "Laboratório de prótese: coroas e facetas", supplier: "Laboratório Dental Souza", category: payables.CategoryLab,
		cents: 138_000, dueDays: 14, method: payables.MethodPix, recurrence: payables.RecurrenceNone},
	{description: "Resinas e adesivos", supplier: "Dental Mais Materiais", category: payables.CategoryMaterials,
		cents: 187_500, dueDays: -5, method: payables.MethodPix, recurrence: payables.RecurrenceNone, paid: true},
	{description: "Internet e telefonia", supplier: "Fibra Net", category: payables.CategoryUtilities,
		cents: 29_900, dueDays: -9, method: payables.MethodBoleto, recurrence: payables.RecurrenceMonthly, paid: true},
	{description: "Honorários da contabilidade", supplier: "Contábil Horizonte", category: payables.CategoryOther,
		cents: 95_000, dueDays: -3, method: payables.MethodPix, recurrence: payables.RecurrenceMonthly, paid: true},
}

// fields converte a conta demo nos campos do service; o vencimento é relativo
// ao dia local de now.
func (d demoPayable) fields(now time.Time) payables.Fields {
	return payables.Fields{
		Description: d.description, Supplier: d.supplier, Category: d.category, AmountCents: d.cents,
		DueDate: dueDate(now, d.dueDays, d.paid), Method: d.method, Recurrence: d.recurrence,
	}
}

// seedPayables grava as contas a pagar demo pelo service (mesmas regras da
// API): cria cada conta e paga as marcadas como pagas. Clínica que já tem
// contas a pagar é pulada inteira, então rodar de novo não duplica nada (a
// baixa de uma conta mensal gera outra, que uma segunda rodada não pode
// recriar).
func seedPayables(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time) error {
	q := db.New(pool)
	svc := payables.NewService(pool, payables.NewRepository(q), nil)

	_, total, err := svc.List(ctx, clinicID, payables.Filter{Status: payables.FilterAll, Due: payables.DueAll}, httpx.Pagination{Page: 1, PageSize: 1})
	if err != nil {
		return fmt.Errorf("list payables: %w", err)
	}
	if total > 0 {
		return nil
	}
	admin, err := q.GetUserByEmail(ctx, demoUsers[0].email)
	if err != nil {
		return fmt.Errorf("get demo admin: %w", err)
	}
	for i, d := range demoPayables {
		created, err := svc.Create(ctx, clinicID, admin.ID, d.fields(now))
		if err != nil {
			return fmt.Errorf("create demo payable %d: %w", i, err)
		}
		if !d.paid {
			continue
		}
		if _, err := svc.Pay(ctx, clinicID, admin.ID, created.ID); err != nil {
			return fmt.Errorf("pay demo payable %d: %w", i, err)
		}
	}
	return nil
}
