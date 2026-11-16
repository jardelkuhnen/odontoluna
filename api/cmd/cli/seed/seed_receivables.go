package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
)

// O cenário de contas a receber do demo (GET /receivables, JBK-129) soma 16
// contas em quatro grupos, com datas relativas ao dia do seed:
//
//	vencidas (4): duas cobranças de manutenção (seed_visit_charges.go) e as
//	  parcelas 4 e 5 do orçamento do paciente 2 (seed_installments.go; a 4ª
//	  com mais de 30 dias)
//	hoje (2): a cobrança da consulta avulsa e o saldo do orçamento sem
//	  parcelas do paciente 4 (seed_payments.go)
//	a vencer (4): a parcela 6 do paciente 2, duas dos pacientes 1 e uma do 8
//	recebidas no mês (6): o orçamento quitado do paciente 3 (sem parcelas),
//	  quatro parcelas quitadas dos pacientes 1 e 8 e a parcela 3 do paciente
//	  2, que venceu há mais de dois meses e foi quitada neste mês (JBK-145:
//	  "recebidas" é pelo dia do pagamento, não pelo vencimento)
//
// Os pacientes 1 e 8 têm orçamento de plano de ortodontia (seed_plans.go),
// que nasce sem parcelas nem pagamentos: aqui ganham o parcelamento e os
// pagamentos que fecham os números acima.

// demoPlanInstallments parcela os orçamentos dos planos de ortodontia. Os
// pagamentos de demoPlanPayments quitam as parcelas em ordem, então as
// primeiras (paidInMonth) vencem no mês corrente e as demais, em até 30 dias,
// ficam a vencer: o paciente 1 quita 3 de 5 e o paciente 8, 1 de 2.
var demoPlanInstallments = []demoInstallment{
	{patient: orthoPatient, dueDays: []int{-28, -14, 0, 14, 28}, paidInMonth: 3, method: payments.MethodBoleto},
	{patient: scheduledOrthoPatient, dueDays: []int{-10, 20}, paidInMonth: 1, method: payments.MethodPix},
}

// demoPlanPayments paga as primeiras parcelas de demoPlanInstallments: 60%
// do orçamento do paciente 1 (3 de 5 parcelas) e 50% do do paciente 8 (1 de 2).
var demoPlanPayments = []demoPayment{
	{patient: orthoPatient, method: payments.MethodPix, percent: 2000, daysAgo: 14, month: thisMonth},
	{patient: orthoPatient, method: payments.MethodCreditCard, installments: 3, percent: 4000, daysAgo: 3, month: thisMonth},
	{patient: scheduledOrthoPatient, method: payments.MethodPix, percent: 5000, daysAgo: 6, month: thisMonth},
}

// seedReceivables parcela e paga os orçamentos dos planos de ortodontia, pelos
// services (mesmas regras da API), para fechar o cenário de contas a receber.
// Orçamento que já tem parcelas ou pagamento é pulado, então rodar de novo
// não duplica nada. Roda depois de seedPlans, que cria esses orçamentos.
func seedReceivables(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time) error {
	if err := applyInstallments(ctx, pool, clinicID, now, demoPlanInstallments); err != nil {
		return fmt.Errorf("plan installments: %w", err)
	}
	if err := applyPayments(ctx, pool, clinicID, now, demoPlanPayments); err != nil {
		return fmt.Errorf("plan payments: %w", err)
	}
	return nil
}
