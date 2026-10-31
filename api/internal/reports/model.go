// Package reports reúne relatórios de leitura sobre os dados da clínica.
package reports

import (
	"slices"
	"strings"
	"time"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// maxRangeDays é o maior intervalo (inclusivo) que o relatório aceita.
const maxRangeDays = 366

var ErrRangeTooLong = httpx.Unprocessable("range_too_long", "O período do relatório pode ter no máximo 366 dias")

// Totals: líquido = recebido - estornado.
type Totals struct {
	ReceivedCents br.Cents
	RefundedCents br.Cents
	NetCents      br.Cents
}

func (t *Totals) add(received, refunded br.Cents) {
	t.ReceivedCents += received
	t.RefundedCents += refunded
	t.NetCents += received - refunded
}

type MethodTotals struct {
	Method string
	Totals
}

type DayTotals struct {
	Date time.Time
	Totals
	Methods []MethodTotals
}

// Row é uma linha agregada do banco: um dia e uma forma de pagamento.
type Row struct {
	Date                         time.Time
	Method                       string
	ReceivedCents, RefundedCents br.Cents
}

// Received é o relatório de recebimentos de um período.
type Received struct {
	From, To time.Time
	Totals
	Methods []MethodTotals
	Days    []DayTotals
}

// checkRange confere o período: from <= to e até maxRangeDays dias.
func checkRange(from, to time.Time) error {
	if to.Before(from) {
		return httpx.ValidationError(map[string]string{"to": "Deve ser igual ou posterior a from"})
	}
	if to.Sub(from)/(24*time.Hour)+1 > maxRangeDays {
		return ErrRangeTooLong
	}
	return nil
}

// aggregate soma as linhas (ordenadas por dia e forma) no total, por forma
// de pagamento e por dia.
func aggregate(from, to time.Time, rows []Row) Received {
	out := Received{From: from, To: to, Methods: []MethodTotals{}, Days: []DayTotals{}}
	for _, r := range rows {
		out.add(r.ReceivedCents, r.RefundedCents)
		addMethod(&out.Methods, r.Method, r.ReceivedCents, r.RefundedCents)
		if n := len(out.Days); n == 0 || !out.Days[n-1].Date.Equal(r.Date) {
			out.Days = append(out.Days, DayTotals{Date: r.Date, Methods: []MethodTotals{}})
		}
		d := &out.Days[len(out.Days)-1]
		d.add(r.ReceivedCents, r.RefundedCents)
		addMethod(&d.Methods, r.Method, r.ReceivedCents, r.RefundedCents)
	}
	slices.SortFunc(out.Methods, func(a, b MethodTotals) int { return strings.Compare(a.Method, b.Method) })
	return out
}

func addMethod(list *[]MethodTotals, method string, received, refunded br.Cents) {
	for i := range *list {
		if (*list)[i].Method == method {
			(*list)[i].add(received, refunded)
			return
		}
	}
	m := MethodTotals{Method: method}
	m.add(received, refunded)
	*list = append(*list, m)
}
