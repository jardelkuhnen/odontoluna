package clinichours

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestParseClock(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"00:00", 0, true},
		{"08:30", hm(8, 30), true},
		{"23:59", hm(23, 59), true},
		{"8:30", 0, false},
		{"24:00", 0, false},
		{"12:60", 0, false},
		{"08:30:00", 0, false},
		{"0830", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseClock(tt.in)
		assert.Equal(t, tt.ok, ok, tt.in)
		assert.Equal(t, tt.want, got, tt.in)
	}
}

func TestFormatClock(t *testing.T) {
	t.Parallel()
	for d, want := range map[time.Duration]string{0: "00:00", hm(8, 5): "08:05", hm(13, 30): "13:30", hm(23, 59): "23:59"} {
		assert.Equal(t, want, formatClock(d))
	}
}

func day(d int) *int { return &d }

func TestToRanges(t *testing.T) {
	t.Parallel()
	got, err := toRanges(putRequest{Hours: []hourRange{
		{Weekday: day(1), OpensAt: "08:00", ClosesAt: "12:00"},
		{Weekday: day(0), OpensAt: "13:15", ClosesAt: "18:45"},
	}})
	require.NoError(t, err)
	assert.Equal(t, []Range{rg(time.Monday, 8, 0, 12, 0), rg(time.Sunday, 13, 15, 18, 45)}, got)

	got, err = toRanges(putRequest{Hours: []hourRange{}})
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestToRangesInvalidClock(t *testing.T) {
	t.Parallel()
	_, err := toRanges(putRequest{Hours: []hourRange{
		{Weekday: day(1), OpensAt: "08:00", ClosesAt: "12:00"},
		{Weekday: day(1), OpensAt: "8h", ClosesAt: "25:00"},
		{Weekday: day(2), OpensAt: "09:00", ClosesAt: "noon"},
	}})
	var e *httpx.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, map[string]string{
		"hours[1].opens_at":  "Horário inválido",
		"hours[1].closes_at": "Horário inválido",
		"hours[2].closes_at": "Horário inválido",
	}, e.Fields)
}

func TestToResponses(t *testing.T) {
	t.Parallel()
	got := toResponses([]Range{rg(time.Saturday, 8, 0, 12, 30)})
	assert.Equal(t, []hourResponse{{Weekday: 6, OpensAt: "08:00", ClosesAt: "12:30"}}, got)
	assert.Empty(t, toResponses(nil))
	assert.NotNil(t, toResponses(nil), "lista vazia, não null, no JSON")
}
