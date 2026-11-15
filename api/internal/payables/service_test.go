//go:build integration

package payables

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

func newService(t *testing.T, now time.Time) (*Service, testutil.Clinics) {
	t.Helper()
	env := testutil.TwoClinics(t)
	svc := NewService(env.Pool, NewRepository(db.New(env.Pool)), nil)
	svc.now = func() time.Time { return now }
	return svc, env
}

func monthly(due time.Time) Fields {
	return Fields{
		Description: "Aluguel", Category: CategoryRent, AmountCents: 350000, DueDate: due, Recurrence: RecurrenceMonthly,
	}
}

func TestPayUsesTodayInSaoPaulo(t *testing.T) {
	// 01:30 UTC de 16/11 ainda é 15/11 em São Paulo.
	svc, env := newService(t, time.Date(2026, 11, 16, 1, 30, 0, 0, time.UTC))
	ctx := context.Background()
	clinic, user := env.A.Clinic.ID, env.A.Admin.ID

	p, err := svc.Create(ctx, clinic, user, monthly(date(2026, 11, 15)))
	require.NoError(t, err)
	assert.Equal(t, StatusDueToday, p.Status, "vence hoje em São Paulo")

	paid, err := svc.Pay(ctx, clinic, user, p.ID)
	require.NoError(t, err)
	assert.Equal(t, date(2026, 11, 15), *paid.PaidAt)
	assert.Equal(t, StatusPaid, paid.Status)
	assert.Equal(t, user, *paid.PaidBy)
}

func TestPayRecurrenceIsIdempotent(t *testing.T) {
	svc, env := newService(t, time.Date(2026, 11, 15, 15, 0, 0, 0, time.UTC))
	ctx := context.Background()
	clinic, user := env.A.Clinic.ID, env.A.Admin.ID

	p, err := svc.Create(ctx, clinic, user, monthly(date(2027, 1, 31)))
	require.NoError(t, err)
	_, err = svc.Pay(ctx, clinic, user, p.ID)
	require.NoError(t, err)
	_, err = svc.Unpay(ctx, clinic, p.ID)
	require.NoError(t, err)
	_, err = svc.Pay(ctx, clinic, user, p.ID)
	require.NoError(t, err)

	all, err := svc.Export(ctx, clinic, Filter{Status: FilterAll, Due: DueAll})
	require.NoError(t, err)
	var nexts []Payable
	for _, c := range all {
		if c.PreviousID != nil && *c.PreviousID == p.ID {
			nexts = append(nexts, c)
		}
	}
	require.Len(t, nexts, 1)
	assert.Equal(t, date(2027, 2, 28), nexts[0].DueDate)
	assert.Equal(t, user, nexts[0].CreatedBy)
}

func TestPayConcurrentCreatesOneNext(t *testing.T) {
	svc, env := newService(t, time.Date(2026, 11, 15, 15, 0, 0, 0, time.UTC))
	ctx := context.Background()
	clinic, user := env.A.Clinic.ID, env.A.Admin.ID

	p, err := svc.Create(ctx, clinic, user, monthly(date(2026, 11, 5)))
	require.NoError(t, err)

	const workers = 8
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = svc.Pay(ctx, clinic, user, p.ID)
		}()
	}
	wg.Wait()

	var ok int
	for _, err := range errs {
		switch err {
		case nil:
			ok++
		default:
			assert.ErrorIs(t, err, ErrAlreadyPaid)
		}
	}
	assert.Equal(t, 1, ok, "só uma baixa vale")

	open, err := svc.Export(ctx, clinic, Filter{Status: FilterOpen, Due: DueAll})
	require.NoError(t, err)
	require.Len(t, open, 1, "uma só conta seguinte")
	assert.Equal(t, date(2026, 12, 5), open[0].DueDate)
}

func TestServiceMapsErrors(t *testing.T) {
	svc, env := newService(t, time.Date(2026, 11, 15, 15, 0, 0, 0, time.UTC))
	ctx := context.Background()
	clinic, other := env.A.Clinic.ID, env.B.Clinic.ID

	_, err := svc.Create(ctx, clinic, env.A.Admin.ID, Fields{})
	var he *httpx.Error
	require.ErrorAs(t, err, &he)
	assert.Equal(t, 422, he.Status)

	p, err := svc.Create(ctx, clinic, env.A.Admin.ID, monthly(date(2026, 11, 20)))
	require.NoError(t, err)
	_, err = svc.Get(ctx, other, p.ID)
	assert.ErrorIs(t, err, ErrPayableNotFound)
	_, err = svc.Update(ctx, other, p.ID, Patch{Description: ptr("x")})
	assert.ErrorIs(t, err, ErrPayableNotFound)
	assert.ErrorIs(t, svc.Archive(ctx, other, p.ID), ErrPayableNotFound)
	_, err = svc.Pay(ctx, other, env.B.Admin.ID, p.ID)
	assert.ErrorIs(t, err, ErrPayableNotFound)
	_, err = svc.Unpay(ctx, clinic, p.ID)
	assert.ErrorIs(t, err, ErrNotPaid)
}
