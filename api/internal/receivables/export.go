package receivables

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

var methodLabels = map[payments.Method]string{
	payments.MethodPix: "PIX", payments.MethodCash: "Dinheiro", payments.MethodDebitCard: "Cartão de débito",
	payments.MethodCreditCard: "Cartão de crédito", payments.MethodBoleto: "Boleto",
	payments.MethodBankTransfer: "Transferência",
}

var csvHeader = []string{"Paciente", "Origem", "Vencimento", "Valor (R$)", "Forma", "Situação", "Recebimento"}

// csvRecords monta o CSV da exportação: cabeçalho e uma linha por conta, com
// valor em reais com vírgula (o da lista: o que falta receber, ou o total na
// quitada) e datas dd/mm/aaaa. Recebimento é o dia do pagamento que quitou a
// conta, vazio na que está em aberto.
func csvRecords(rows []Row) [][]string {
	out := make([][]string, 0, len(rows)+1)
	out = append(out, csvHeader)
	for _, r := range rows {
		out = append(out, []string{
			csvText(r.PatientName), csvText(originLabel(r)), r.DueDate.Format("02/01/2006"),
			reais(r.Value()), methodLabel(r), statusLabel(r.Status, r.Days), paidOnLabel(r),
		})
	}
	return out
}

// paidOnLabel é o dia do pagamento que quitou a conta, dd/mm/aaaa; vazio se
// está em aberto.
func paidOnLabel(r Row) string {
	if r.PaidOn.IsZero() {
		return ""
	}
	return r.PaidOn.Format("02/01/2006")
}

// originLabel é o texto da origem: "Orçamento #0042 · parcela 2 de 6",
// "Orçamento #0042 · saldo", "Manutenção · Plano #0012" ou "Limpeza ·
// consulta avulsa".
func originLabel(r Row) string {
	o := r.Origin
	switch r.Kind {
	case KindInstallment:
		return fmt.Sprintf("Orçamento #%04d · parcela %d de %d", *o.QuoteNumber, *o.InstallmentNumber, *o.InstallmentCount)
	case KindQuoteBalance:
		return fmt.Sprintf("Orçamento #%04d · saldo", *o.QuoteNumber)
	}
	if o.PlanNumber != nil {
		return fmt.Sprintf("%s · Plano #%04d", *o.ProcedureName, *o.PlanNumber)
	}
	return *o.ProcedureName + " · consulta avulsa"
}

// methodLabel é a forma da conta, "—" sem ela; no crédito vai o parcelamento
// ("Cartão de crédito · 3x").
func methodLabel(r Row) string {
	if r.Method == nil {
		return "—"
	}
	label := methodLabels[*r.Method]
	if r.Installments != nil {
		label += " · " + strconv.Itoa(int(*r.Installments)) + "x"
	}
	return label
}

// statusLabel é o texto da situação: "Vencida há 3 dias", "Vence hoje",
// "Em 3 dias" (no singular, "1 dia") ou "Recebida".
func statusLabel(status Status, days int) string {
	switch status {
	case StatusOverdue:
		return "Vencida há " + dayCount(days)
	case StatusDueToday:
		return "Vence hoje"
	case StatusUpcoming:
		return "Em " + dayCount(days)
	case StatusPaid:
		return "Recebida"
	}
	return ""
}

func dayCount(n int) string {
	if n == 1 {
		return "1 dia"
	}
	return strconv.Itoa(n) + " dias"
}

// reais formata centavos como reais com vírgula, sem separador de milhar
// (1234567 -> "12345,67").
func reais(c br.Cents) string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}
	return fmt.Sprintf("%s%d,%02d", sign, c/100, c%100)
}

// csvText neutraliza texto digitado que o Excel leria como fórmula
// (começa com = + - @, tabulação ou retorno de carro).
func csvText(s string) string {
	if strings.ContainsAny(s[:min(1, len(s))], "=+-@\t\r") {
		return "'" + s
	}
	return s
}
