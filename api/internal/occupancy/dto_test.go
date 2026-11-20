package occupancy

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestParseWeeks(t *testing.T) {
	t.Parallel()
	invalid := httpx.ValidationError(map[string]string{"weeks": "Número inteiro inválido"})
	tests := []struct {
		name, query string
		want        int
		err         error
	}{
		{"padrão", "", 8, nil},
		{"quatro", "weeks=4", 4, nil},
		{"texto", "weeks=x", 0, invalid},
		{"decimal", "weeks=2.5", 0, invalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			q, _ := url.ParseQuery(tt.query)
			got, err := parseWeeks(q)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.err, err)
		})
	}
}

func TestToResponse(t *testing.T) {
	t.Parallel()
	got := toResponse(compute(date(sunday), 1, br.SaoPaulo, clinicWeek(), []Room{roomA}, []Appointment{appt(roomA, "2026-11-16 09:00", "2026-11-16 10:00")}))
	assert.Equal(t, occupancyResponse{
		Through: sunday,
		Weeks:   []weekResponse{{Start: "2026-11-16", CapacityMinutes: 2940, BookedMinutes: 60}},
		Rooms:   []roomResponse{{ID: roomA.ID, Name: "Sala 1", CapacityMinutes: 2940, BookedMinutes: 60}},
	}, got)
}
