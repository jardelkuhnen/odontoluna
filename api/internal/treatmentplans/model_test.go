package treatmentplans

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

func ptr[T any](v T) *T { return &v }

func TestNext(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cur         Status
		a           Action
		reason      CloseReason
		hasAccepted bool
		want        Status
		wantReason  *CloseReason
		wantErr     error
	}{
		{name: "confirm draft stays draft", cur: StatusDraft, a: ActionConfirm, want: StatusDraft},
		{name: "confirm pending", cur: StatusPending, a: ActionConfirm, wantErr: ErrInvalidTransition},
		{name: "confirm active", cur: StatusActive, a: ActionConfirm, wantErr: ErrInvalidTransition},
		{name: "complete active", cur: StatusActive, a: ActionComplete, want: StatusCompleted},
		{name: "complete draft", cur: StatusDraft, a: ActionComplete, wantErr: ErrInvalidTransition},
		{name: "complete closed", cur: StatusClosed, a: ActionComplete, wantErr: ErrInvalidTransition},
		{name: "close draft", cur: StatusDraft, a: ActionClose, reason: ReasonCancelled, want: StatusClosed, wantReason: ptr(ReasonCancelled)},
		{name: "close pending", cur: StatusPending, a: ActionClose, reason: ReasonExpired, want: StatusClosed, wantReason: ptr(ReasonExpired)},
		{name: "close active", cur: StatusActive, a: ActionClose, reason: ReasonAbandoned, want: StatusClosed, wantReason: ptr(ReasonAbandoned)},
		{name: "close with refused", cur: StatusPending, a: ActionClose, reason: ReasonRefused, want: StatusClosed, wantReason: ptr(ReasonRefused)},
		{name: "close completed", cur: StatusCompleted, a: ActionClose, reason: ReasonCancelled, wantErr: ErrInvalidTransition},
		{name: "close closed", cur: StatusClosed, a: ActionClose, reason: ReasonCancelled, wantErr: ErrInvalidTransition},
		{name: "reopen without accepted quote", cur: StatusClosed, a: ActionReopen, want: StatusDraft},
		{name: "reopen with accepted quote", cur: StatusClosed, a: ActionReopen, hasAccepted: true, want: StatusActive},
		{name: "reopen active", cur: StatusActive, a: ActionReopen, wantErr: ErrInvalidTransition},
		{name: "unknown action", cur: StatusDraft, a: Action("x"), wantErr: ErrInvalidTransition},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, why, err := next(tt.cur, tt.a, tt.reason, tt.hasAccepted)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantReason, why)
		})
	}
}

func TestNextCloseNeedsValidReason(t *testing.T) {
	t.Parallel()
	for _, reason := range []CloseReason{"", "other"} {
		_, _, err := next(StatusActive, ActionClose, reason, false)
		var e *httpx.Error
		require.ErrorAs(t, err, &e, string(reason))
		assert.Equal(t, "Motivo inválido", e.Fields["reason"])
	}
}

func TestQuoteDecided(t *testing.T) {
	t.Parallel()
	refused := ptr(ReasonRefused)
	tests := []struct {
		name       string
		cur        Status
		reason     *CloseReason
		a          quotes.Action
		want       Status
		wantReason *CloseReason
	}{
		{name: "present moves draft to pending", cur: StatusDraft, a: quotes.ActionPresent, want: StatusPending},
		{name: "present keeps active (complementary quote)", cur: StatusActive, a: quotes.ActionPresent, want: StatusActive},
		{name: "accept activates pending", cur: StatusPending, a: quotes.ActionAccept, want: StatusActive},
		{name: "accept keeps active", cur: StatusActive, a: quotes.ActionAccept, want: StatusActive},
		{name: "accept ignored when closed", cur: StatusClosed, reason: ptr(ReasonCancelled), a: quotes.ActionAccept, want: StatusClosed, wantReason: ptr(ReasonCancelled)},
		{name: "reject closes pending as refused", cur: StatusPending, a: quotes.ActionReject, want: StatusClosed, wantReason: refused},
		{name: "reject keeps active", cur: StatusActive, a: quotes.ActionReject, want: StatusActive},
		{name: "reopen returns pending to draft", cur: StatusPending, a: quotes.ActionReopen, want: StatusDraft},
		{name: "reopen returns refused to draft", cur: StatusClosed, reason: refused, a: quotes.ActionReopen, want: StatusDraft},
		{name: "reopen keeps cancelled closed", cur: StatusClosed, reason: ptr(ReasonCancelled), a: quotes.ActionReopen, want: StatusClosed, wantReason: ptr(ReasonCancelled)},
		{name: "reopen keeps active", cur: StatusActive, a: quotes.ActionReopen, want: StatusActive},
		{name: "reopen keeps closed without reason", cur: StatusClosed, a: quotes.ActionReopen, want: StatusClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, why := quoteDecided(tt.cur, tt.reason, tt.a)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantReason, why)
		})
	}
}

func TestLineTotal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		sessions int32
		unit     br.Cents
		discount br.Cents
		want     br.Cents
		ok       bool
	}{
		{"no discount", 3, 15000, 0, 45000, true},
		{"discount", 2, 15000, 500, 29500, true},
		{"discount equal to gross", 2, 100, 200, 0, true},
		{"discount above gross", 2, 100, 201, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := lineTotal(tt.sessions, tt.unit, tt.discount)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestPriceOn(t *testing.T) {
	t.Parallel()
	// R$ 200 desde 01/01/2026, reajuste para R$ 220 a partir de 01/01/2027.
	prices := []Price{
		{PriceCents: 22000, StartsOn: date(2027, 1, 1)},
		{PriceCents: 20000, StartsOn: date(2026, 1, 1)},
	}
	tests := []struct {
		name string
		day  time.Time
		want br.Cents
		ok   bool
	}{
		{"before the first price", date(2025, 12, 31), 0, false},
		{"first price day", date(2026, 1, 1), 20000, true},
		{"day before adjustment", date(2026, 12, 31), 20000, true},
		{"adjustment day", date(2027, 1, 1), 22000, true},
		{"after adjustment", date(2027, 6, 1), 22000, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := priceOn(prices, tt.day)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
	_, ok := priceOn(nil, date(2026, 1, 1))
	assert.False(t, ok)
}

func TestKindAndStatusValid(t *testing.T) {
	t.Parallel()
	assert.True(t, KindGeneral.valid())
	assert.True(t, KindOrthodontics.valid())
	assert.False(t, Kind("x").valid())
	assert.False(t, Kind("").valid())
	for _, s := range []Status{StatusDraft, StatusPending, StatusActive, StatusCompleted, StatusClosed} {
		assert.True(t, s.valid(), s)
	}
	assert.False(t, Status("x").valid())
	assert.True(t, ReasonRefused.valid())
	assert.False(t, CloseReason("x").valid())
	assert.True(t, ItemFixed.valid())
	assert.True(t, ItemMaintenance.valid())
	assert.False(t, ItemType("x").valid())
}
