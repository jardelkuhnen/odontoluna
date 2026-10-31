package treatmentplans

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

func TestSuggestStart(t *testing.T) {
	t.Parallel()
	sp := br.SaoPaulo
	at := func(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, sp) }
	tests := []struct {
		name     string
		from     time.Time
		interval int
		want     time.Time
	}{
		{"30 days lands on the same weekday four weeks later", at(2030, 3, 4, 9, 0), 30, at(2030, 4, 1, 9, 0)},
		{"31 days rounds forward to four weeks", at(2030, 3, 4, 9, 0), 31, at(2030, 4, 1, 9, 0)},
		{"32 days rounds to five weeks", at(2030, 3, 4, 9, 0), 32, at(2030, 4, 8, 9, 0)},
		{"exact multiple of seven is kept", at(2030, 3, 4, 9, 0), 28, at(2030, 4, 1, 9, 0)},
		{"keeps the wall clock time", at(2030, 3, 6, 14, 30), 30, at(2030, 4, 3, 14, 30)},
		{"tie goes to the earlier week", at(2030, 3, 4, 9, 0), 10, at(2030, 3, 11, 9, 0)},
		{"short interval never falls on the same day", at(2030, 3, 4, 9, 0), 1, at(2030, 3, 11, 9, 0)},
		{"evening in Sao Paulo stays on the local day", at(2030, 3, 4, 22, 0), 30, at(2030, 4, 1, 22, 0)},
		{"crosses the year", at(2030, 12, 30, 8, 0), 30, at(2031, 1, 27, 8, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := suggestStart(tt.from.UTC(), tt.interval, sp)
			assert.True(t, tt.want.Equal(got), "want %s, got %s", tt.want, got.In(sp))
			assert.Equal(t, tt.from.Weekday(), got.In(sp).Weekday())
		})
	}
}
