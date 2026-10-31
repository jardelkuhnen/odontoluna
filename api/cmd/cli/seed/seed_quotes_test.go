package seed

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

func TestQuoteActions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		to   quotes.Status
		want []quotes.Action
	}{
		{quotes.StatusDraft, nil},
		{quotes.StatusPresented, []quotes.Action{quotes.ActionPresent}},
		{quotes.StatusAccepted, []quotes.Action{quotes.ActionPresent, quotes.ActionAccept}},
		{quotes.StatusRejected, []quotes.Action{quotes.ActionPresent, quotes.ActionReject}},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, quoteActions(tt.to), tt.to)
	}
}

func TestValidUntil(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, now string
		days      int
		want      string
	}{
		{"future", "2026-10-21 15:00", 10, "2026-10-31"},
		{"expired", "2026-10-21 15:00", -5, "2026-10-16"},
		{"local evening still same local day", "2026-10-21 22:30", 0, "2026-10-21"},
		{"month rollover", "2026-10-25 10:00", 10, "2026-11-04"},
	}
	for _, tt := range tests {
		got := validUntil(at(tt.now[:10], tt.now[11:]), tt.days)
		assert.Equal(t, tt.want, got.Format(time.DateOnly), tt.name)
		assert.Equal(t, time.UTC, got.Location(), tt.name)
	}
}

func TestDemoQuotesAreValid(t *testing.T) {
	t.Parallel()
	assert.GreaterOrEqual(t, len(demoQuotes), 10)
	seen := map[quotes.Status]int{}
	for i, q := range demoQuotes {
		seen[q.status]++
		require.Less(t, q.patient, len(demoPatients), "quote %d", i)
		require.NotEmpty(t, q.items, "quote %d", i)
		for _, it := range q.items {
			assert.NotEmpty(t, it.code, "quote %d", i)
			assert.GreaterOrEqual(t, it.quantity, int32(1), "quote %d", i)
			assert.True(t, it.tooth == "" || len(it.tooth) == 2, "quote %d tooth %q", i, it.tooth)
		}
		assert.Equal(t, q.status == quotes.StatusRejected, q.reason != "", "quote %d: motivo só na recusa", i)
	}
	for _, s := range []quotes.Status{quotes.StatusDraft, quotes.StatusPresented, quotes.StatusAccepted, quotes.StatusRejected} {
		assert.Positive(t, seen[s], "falta orçamento %s", s)
	}
}
