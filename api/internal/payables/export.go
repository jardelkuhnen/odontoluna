package payables

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

var (
	categoryLabels = map[string]string{
		CategoryRent: "Aluguel", CategoryPayroll: "Pessoal", CategoryTaxes: "Impostos",
		CategoryMaterials: "Materiais", CategoryLab: "Laboratório", CategoryUtilities: "Contas de consumo",
		CategoryOther: "Outras",
	}
	methodLabels = map[string]string{
		MethodPix: "PIX", MethodCash: "Dinheiro", MethodDebitCard: "Cartão de débito",
		MethodCreditCard: "Cartão de crédito", MethodBoleto: "Boleto", MethodBankTransfer: "Transferência",
	}
)

var csvHeader = []string{"Descrição", "Fornecedor", "Categoria", "Vencimento", "Valor (R$)", "Forma", "Situação", "Pago em", "Observações"}

// csvRecords monta o CSV da exportação: cabeçalho e uma linha por conta, com
// valor em reais com vírgula e datas dd/mm/aaaa. ps traz Status e Days.
func csvRecords(ps []Payable) [][]string {
	out := make([][]string, 0, len(ps)+1)
	out = append(out, csvHeader)
	for _, p := range ps {
		paidAt := ""
		if p.PaidAt != nil {
			paidAt = p.PaidAt.Format("02/01/2006")
		}
		out = append(out, []string{
			csvText(p.Description), csvText(p.Supplier), categoryLabels[p.Category],
			p.DueDate.Format("02/01/2006"), reais(p.AmountCents), methodLabels[p.Method],
			statusLabel(p.Status, p.Days), paidAt, csvText(p.Notes),
		})
	}
	return out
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

// statusLabel é o texto da situação: "Vencida há 3 dias", "Vence hoje",
// "Em 3 dias" (no singular, "1 dia") ou "Paga".
func statusLabel(status string, days int) string {
	switch status {
	case StatusOverdue:
		return "Vencida há " + dayCount(days)
	case StatusDueToday:
		return "Vence hoje"
	case StatusUpcoming:
		return "Em " + dayCount(days)
	case StatusPaid:
		return "Paga"
	}
	return ""
}

func dayCount(n int) string {
	if n == 1 {
		return "1 dia"
	}
	return strconv.Itoa(n) + " dias"
}

// csvText neutraliza texto digitado que o Excel leria como fórmula
// (começa com = + - @, tabulação ou retorno de carro).
func csvText(s string) string {
	if strings.ContainsAny(s[:min(1, len(s))], "=+-@\t\r") {
		return "'" + s
	}
	return s
}
