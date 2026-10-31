package reports

import (
	"net/url"
	"time"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

const dateLayout = "2006-01-02"

// parseRange lê ?from=&to= (YYYY-MM-DD, obrigatórios).
func parseRange(q url.Values) (from, to time.Time, err error) {
	fields := map[string]string{}
	parse := func(name string, dst *time.Time) {
		v := q.Get(name)
		if v == "" {
			fields[name] = "Campo obrigatório"
			return
		}
		t, perr := time.Parse(dateLayout, v)
		if perr != nil {
			fields[name] = "Data inválida"
			return
		}
		*dst = t
	}
	parse("from", &from)
	parse("to", &to)
	if len(fields) > 0 {
		return from, to, httpx.ValidationError(fields)
	}
	return from, to, nil
}

type totalsResponse struct {
	ReceivedCents int64 `json:"received_cents"`
	RefundedCents int64 `json:"refunded_cents"`
	NetCents      int64 `json:"net_cents"`
}

func toTotals(t Totals) totalsResponse {
	return totalsResponse{int64(t.ReceivedCents), int64(t.RefundedCents), int64(t.NetCents)}
}

type methodResponse struct {
	Method string `json:"method"`
	totalsResponse
}

type dayResponse struct {
	Date string `json:"date"`
	totalsResponse
	ByMethod []methodResponse `json:"by_method"`
}

type receivedResponse struct {
	From string `json:"from"`
	To   string `json:"to"`
	totalsResponse
	ByMethod []methodResponse `json:"by_method"`
	Days     []dayResponse    `json:"days"`
}

func toMethods(ms []MethodTotals) []methodResponse {
	out := make([]methodResponse, len(ms))
	for i, m := range ms {
		out[i] = methodResponse{m.Method, toTotals(m.Totals)}
	}
	return out
}

func toReceived(r Received) receivedResponse {
	out := receivedResponse{
		From: r.From.Format(dateLayout), To: r.To.Format(dateLayout),
		totalsResponse: toTotals(r.Totals), ByMethod: toMethods(r.Methods),
		Days: make([]dayResponse, len(r.Days)),
	}
	for i, d := range r.Days {
		out.Days[i] = dayResponse{Date: d.Date.Format(dateLayout), totalsResponse: toTotals(d.Totals), ByMethod: toMethods(d.Methods)}
	}
	return out
}
