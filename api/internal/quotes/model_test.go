package quotes

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func ptr[T any](v T) *T { return &v }

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var e *httpx.Error
	require.ErrorAs(t, err, &e)
	return e.Fields
}

func TestDecide(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2030, 1, 2, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(48 * time.Hour)
	presented := decision{Status: StatusPresented, PresentedAt: &t0}
	rejected := decision{Status: StatusRejected, PresentedAt: &t0, DecidedAt: &t1, RejectionReason: ptr("caro")}

	tests := []struct {
		name   string
		cur    decision
		action Action
		reason string
		want   decision
	}{
		{"apresentar rascunho", decision{Status: StatusDraft}, ActionPresent, "",
			decision{Status: StatusPresented, PresentedAt: &t1}},
		{"aceitar apresentado", presented, ActionAccept, "",
			decision{Status: StatusAccepted, PresentedAt: &t0, DecidedAt: &t1}},
		{"recusar apresentado", presented, ActionReject, "  muito caro ",
			decision{Status: StatusRejected, PresentedAt: &t0, DecidedAt: &t1, RejectionReason: ptr("muito caro")}},
		{"reabrir apresentado", presented, ActionReopen, "", decision{Status: StatusDraft}},
		{"reabrir recusado apaga datas e motivo", rejected, ActionReopen, "", decision{Status: StatusDraft}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := decide(tt.cur, tt.action, tt.reason, t1)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDecideInvalidTransition(t *testing.T) {
	t.Parallel()
	allowed := map[Action][]Status{
		ActionPresent: {StatusDraft},
		ActionAccept:  {StatusPresented},
		ActionReject:  {StatusPresented},
		ActionReopen:  {StatusPresented, StatusRejected},
	}
	for action, from := range allowed {
		for _, st := range []Status{StatusDraft, StatusPresented, StatusAccepted, StatusRejected} {
			if contains(from, st) {
				continue
			}
			_, err := decide(decision{Status: st}, action, "motivo", time.Now())
			assert.ErrorIs(t, err, ErrInvalidTransition, "%s a partir de %s", action, st)
		}
	}
	_, err := decide(decision{Status: StatusDraft}, Action("nope"), "", time.Now())
	assert.ErrorIs(t, err, ErrInvalidTransition)
}

func contains(ss []Status, s Status) bool {
	for _, v := range ss {
		if v == s {
			return true
		}
	}
	return false
}

func TestDecideRejectReason(t *testing.T) {
	t.Parallel()
	cur := decision{Status: StatusPresented}
	now := time.Now()

	for _, reason := range []string{"", "   \n"} {
		_, err := decide(cur, ActionReject, reason, now)
		assert.Equal(t, map[string]string{"reason": "Campo obrigatório"}, fieldsOf(t, err))
	}

	_, err := decide(cur, ActionReject, strings.Repeat("é", maxReasonLength), now)
	assert.NoError(t, err)
	_, err = decide(cur, ActionReject, strings.Repeat("é", maxReasonLength+1), now)
	assert.Equal(t, map[string]string{"reason": "Deve ter no máximo 500 caracteres"}, fieldsOf(t, err))
}

func TestLineTotal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		qty      int32
		price    br.Cents
		discount br.Cents
		want     br.Cents
		ok       bool
	}{
		{"uma unidade sem desconto", 1, 15000, 0, 15000, true},
		{"quantidade multiplica", 3, 3333, 0, 9999, true},
		{"com desconto", 2, 10000, 2500, 17500, true},
		{"desconto igual ao bruto zera", 2, 10000, 20000, 0, true},
		{"desconto acima do bruto", 2, 10000, 20001, 0, false},
		{"preço zero", 5, 0, 0, 0, true},
		{"máximo sem estourar", 999, 100_000_000, 0, 99_900_000_000, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := lineTotal(tt.qty, tt.price, tt.discount)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTotals(t *testing.T) {
	t.Parallel()
	items := []Item{{TotalCents: 9999}, {TotalCents: 17500}, {TotalCents: 1}}

	sub, total, err := totals(items, 0)
	require.NoError(t, err)
	assert.Equal(t, br.Cents(27500), sub)
	assert.Equal(t, br.Cents(27500), total)

	sub, total, err = totals(items, 7500)
	require.NoError(t, err)
	assert.Equal(t, br.Cents(27500), sub)
	assert.Equal(t, br.Cents(20000), total)

	_, total, err = totals(items, 27500)
	require.NoError(t, err)
	assert.Zero(t, total)

	_, _, err = totals(items, 27501)
	assert.Equal(t, map[string]string{"discount_cents": "Não pode ser maior que o subtotal"}, fieldsOf(t, err))

	sub, total, err = totals(nil, 0)
	require.NoError(t, err)
	assert.Zero(t, sub+total)
	_, _, err = totals(nil, 1)
	assert.Error(t, err)
}

func TestValidTooth(t *testing.T) {
	t.Parallel()
	valid := []string{"11", "18", "21", "28", "38", "41", "48", "51", "55", "65", "75", "85"}
	invalid := []string{"", "1", "10", "19", "20", "29", "30", "49", "50", "56", "66", "76", "86", "90", "00", "111", "1a", "a1", " 16"}
	for _, s := range valid {
		assert.True(t, ValidTooth(s), s)
	}
	for _, s := range invalid {
		assert.False(t, ValidTooth(s), s)
	}
}

func TestClean(t *testing.T) {
	t.Parallel()
	assert.Nil(t, Clean(nil))
	assert.Nil(t, Clean(ptr("  \t")))
	assert.Equal(t, ptr("a b"), Clean(ptr("  a b ")))
}

func TestStatusValid(t *testing.T) {
	t.Parallel()
	for _, s := range []Status{StatusDraft, StatusPresented, StatusAccepted, StatusRejected} {
		assert.True(t, s.valid(), s)
	}
	for _, s := range []Status{"", "DRAFT", "paid"} {
		assert.False(t, s.valid(), s)
	}
}
