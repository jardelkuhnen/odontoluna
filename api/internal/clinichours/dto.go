package clinichours

import (
	"fmt"
	"time"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// clockLayout é o formato dos horários na API: "08:00".
const clockLayout = "15:04"

// putRequest traz a semana inteira; lista vazia deixa a clínica sem
// horário cadastrado. No máximo 70 faixas na semana, sem limite por dia.
type putRequest struct {
	Hours []hourRange `json:"hours" validate:"required,max=70,dive"`
}

type hourRange struct {
	Weekday  *int   `json:"weekday" validate:"required,gte=0,lte=6"`
	OpensAt  string `json:"opens_at" validate:"required"`
	ClosesAt string `json:"closes_at" validate:"required"`
}

type hourResponse struct {
	Weekday  int    `json:"weekday"`
	OpensAt  string `json:"opens_at"`
	ClosesAt string `json:"closes_at"`
}

// toRanges converte o pedido já validado pelas tags; horário fora do
// formato HH:MM vira erro no campo.
func toRanges(req putRequest) ([]Range, error) {
	out := make([]Range, len(req.Hours))
	fields := map[string]string{}
	for i, h := range req.Hours {
		opens, ok := parseClock(h.OpensAt)
		if !ok {
			fields[field(i, "opens_at")] = "Horário inválido"
		}
		closes, ok := parseClock(h.ClosesAt)
		if !ok {
			fields[field(i, "closes_at")] = "Horário inválido"
		}
		out[i] = Range{Weekday: time.Weekday(*h.Weekday), OpensAt: opens, ClosesAt: closes}
	}
	if len(fields) > 0 {
		return nil, httpx.ValidationError(fields)
	}
	return out, nil
}

// parseClock lê "HH:MM" (00:00 a 23:59) como duração desde a meia-noite.
func parseClock(s string) (time.Duration, bool) {
	t, err := time.Parse(clockLayout, s)
	if err != nil || len(s) != len(clockLayout) {
		return 0, false
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, true
}

func formatClock(d time.Duration) string {
	return fmt.Sprintf("%02d:%02d", int(d/time.Hour), int(d%time.Hour/time.Minute))
}

func toResponses(rs []Range) []hourResponse {
	out := make([]hourResponse, len(rs))
	for i, r := range rs {
		out[i] = hourResponse{Weekday: int(r.Weekday), OpensAt: formatClock(r.OpensAt), ClosesAt: formatClock(r.ClosesAt)}
	}
	return out
}
