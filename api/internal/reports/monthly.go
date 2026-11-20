package reports

import (
	"time"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

const (
	minMonths     = 2 // o mês atual e o anterior, base da comparação
	maxMonths     = 12
	defaultMonths = 12
)

// checkMonths limita o gráfico a 2–12 meses: 12 meses cabem nos 366 dias que
// o relatório de recebimentos aceita.
func checkMonths(months int) error {
	if months < minMonths || months > maxMonths {
		return httpx.ValidationError(map[string]string{"months": "Deve ficar entre 2 e 12"})
	}
	return nil
}

// MonthTotals é a receita de um mês. Partial marca o mês em andamento.
type MonthTotals struct {
	Month time.Time // dia 1 do mês, data sem hora
	Totals
	Partial bool
}

// Comparison é a receita líquida do mês anterior do dia 1 até ThroughDay, o
// mesmo ponto do mês atual: o mês em andamento não se compara com um mês
// fechado.
type Comparison struct {
	Month      time.Time
	ThroughDay int
	NetCents   br.Cents
}

// MonthlyRevenue é a receita dos últimos meses, do mais antigo ao atual.
type MonthlyRevenue struct {
	Through    time.Time // último dia contado (hoje), data sem hora
	Months     []MonthTotals
	Comparison Comparison
}

// localDate devolve a data (sem hora, em UTC) de now no fuso da clínica.
func localDate(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func firstOfMonth(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// monthlyWindow devolve o período lido: do dia 1 do mês mais antigo até hoje.
func monthlyWindow(today time.Time, months int) (from, to time.Time) {
	return firstOfMonth(today).AddDate(0, -(months - 1), 0), today
}

// aggregateMonthly soma as linhas diárias por mês (meses sem recebimento
// entram zerados) e calcula a base de comparação do mês atual. Mesma regra
// do relatório de recebimentos: o estorno conta no dia em que foi lançado.
func aggregateMonthly(today time.Time, months int, rows []Row) MonthlyRevenue {
	from, _ := monthlyWindow(today, months)
	out := MonthlyRevenue{Through: today, Months: make([]MonthTotals, months)}
	for i := range out.Months {
		out.Months[i].Month = from.AddDate(0, i, 0)
	}
	current := firstOfMonth(today)
	out.Months[months-1].Partial = true

	prev := current.AddDate(0, -1, 0)
	daysInPrev := int(current.Sub(prev).Hours() / 24)
	out.Comparison = Comparison{Month: prev, ThroughDay: min(today.Day(), daysInPrev)}

	for _, r := range rows {
		m := firstOfMonth(r.Date)
		idx := (m.Year()-from.Year())*12 + int(m.Month()-from.Month())
		if idx < 0 || idx >= months {
			continue
		}
		out.Months[idx].add(r.ReceivedCents, r.RefundedCents)
		if m.Equal(prev) && r.Date.Day() <= out.Comparison.ThroughDay {
			out.Comparison.NetCents += r.ReceivedCents - r.RefundedCents
		}
	}
	return out
}
