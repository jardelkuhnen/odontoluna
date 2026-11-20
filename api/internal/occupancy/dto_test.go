package occupancy

import (
	"net/url"
	"testing"
	"time"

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
			got, err := parseWeeks(q, 8)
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

func TestParseWeeksUsesTheCallerDefault(t *testing.T) {
	t.Parallel()
	got, err := parseWeeks(url.Values{}, 4)
	assert.NoError(t, err)
	assert.Equal(t, 4, got)
	got, err = parseWeeks(url.Values{"weeks": {"6"}}, 4)
	assert.NoError(t, err)
	assert.Equal(t, 6, got)
}

func TestToHeatmapResponse(t *testing.T) {
	t.Parallel()
	hm := computeHeatmap(date(sunday), 1, br.SaoPaulo, []HourRange{{time.Sunday, h(9, 0), h(10, 0)}, {time.Monday, h(8, 0), h(9, 0)}},
		[]Room{roomA}, []Appointment{appt(roomA, "2026-11-09 08:00", "2026-11-09 08:30")})
	assert.Equal(t, heatmapResponse{
		From: "2026-11-09", To: "2026-11-15", Weeks: 1,
		Cells: []heatCellResponse{
			{Weekday: 1, Hour: 8, CapacityMinutes: 60, BookedMinutes: 30},
			{Weekday: 0, Hour: 9, CapacityMinutes: 60},
		},
	}, toHeatmapResponse(hm))
}

func TestToHeatmapResponseEmptyCellsIsNotNil(t *testing.T) {
	t.Parallel()
	got := toHeatmapResponse(computeHeatmap(date(sunday), 1, br.SaoPaulo, nil, nil, nil))
	assert.NotNil(t, got.Cells)
	assert.Empty(t, got.Cells)
}
