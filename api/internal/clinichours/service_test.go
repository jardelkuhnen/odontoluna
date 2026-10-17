//go:build integration

package clinichours_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/clinichours"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

func hm(h, m int) time.Duration { return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute }

func newService(env testutil.Clinics) *clinichours.Service {
	return clinichours.NewService(env.Pool, clinichours.NewRepository(db.New(env.Pool)))
}

// Replace grava a semana inteira e List devolve por dia e abertura, com os
// horários do banco convertidos de volta sem perda.
func TestServiceReplaceAndList(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env)
	clinicID := env.A.Clinic.ID

	got, err := svc.List(ctx, clinicID)
	require.NoError(t, err)
	assert.Empty(t, got)

	week := []clinichours.Range{
		{Weekday: time.Saturday, OpensAt: hm(8, 0), ClosesAt: hm(12, 0)},
		{Weekday: time.Monday, OpensAt: hm(13, 15), ClosesAt: hm(18, 45)},
		{Weekday: time.Monday, OpensAt: hm(8, 0), ClosesAt: hm(12, 0)},
		{Weekday: time.Sunday, OpensAt: 0, ClosesAt: hm(23, 59)},
	}
	want := []clinichours.Range{week[3], week[2], week[1], week[0]}
	got, err = svc.Replace(ctx, clinicID, week)
	require.NoError(t, err)
	assert.Equal(t, want, got, "Replace devolve a semana salva")

	got, err = svc.List(ctx, clinicID)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	got, err = svc.Replace(ctx, clinicID, nil)
	require.NoError(t, err)
	assert.Empty(t, got, "semana vazia apaga tudo")
}

// Semana com sobreposição não chega ao banco: a anterior fica intacta.
func TestServiceReplaceInvalidKeepsWeek(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env)
	clinicID := env.A.Clinic.ID
	before, err := svc.Replace(ctx, clinicID, []clinichours.Range{{Weekday: time.Monday, OpensAt: hm(8, 0), ClosesAt: hm(12, 0)}})
	require.NoError(t, err)

	_, err = svc.Replace(ctx, clinicID, []clinichours.Range{
		{Weekday: time.Tuesday, OpensAt: hm(8, 0), ClosesAt: hm(12, 0)},
		{Weekday: time.Tuesday, OpensAt: hm(11, 0), ClosesAt: hm(13, 0)},
	})
	var e *httpx.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, "validation_error", e.Code)

	got, err := svc.List(ctx, clinicID)
	require.NoError(t, err)
	assert.Equal(t, before, got)
}

// Isolamento (AGENTS.md §6): trocar a semana de uma clínica não lê nem
// apaga as faixas de outra.
func TestServiceIsolation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env)
	a := []clinichours.Range{{Weekday: time.Monday, OpensAt: hm(8, 0), ClosesAt: hm(12, 0)}}
	_, err := svc.Replace(ctx, env.A.Clinic.ID, a)
	require.NoError(t, err)

	got, err := svc.List(ctx, env.B.Clinic.ID)
	require.NoError(t, err)
	assert.Empty(t, got)

	_, err = svc.Replace(ctx, env.B.Clinic.ID, nil)
	require.NoError(t, err)
	got, err = svc.List(ctx, env.A.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, a, got)
}

// O banco também barra a sobreposição (clinic_hours_no_overlap), para
// gravações que não passem pelo service; encostar e outra clínica podem.
func TestNoOverlapConstraint(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	insert := func(clinicID any, weekday int, opens, closes string) error {
		_, err := env.Pool.Exec(ctx,
			`insert into clinic_hours (clinic_id, weekday, opens_at, closes_at) values ($1, $2, $3, $4)`,
			clinicID, weekday, opens, closes)
		return err
	}
	require.NoError(t, insert(env.A.Clinic.ID, 1, "08:00", "12:00"))
	require.NoError(t, insert(env.A.Clinic.ID, 1, "12:00", "13:00"), "encostada")
	require.NoError(t, insert(env.A.Clinic.ID, 2, "08:00", "12:00"), "outro dia")
	require.NoError(t, insert(env.B.Clinic.ID, 1, "08:00", "12:00"), "outra clínica")

	for _, tt := range []struct{ opens, closes string }{{"11:59", "14:00"}, {"09:00", "10:00"}, {"07:00", "18:00"}} {
		err := insert(env.A.Clinic.ID, 1, tt.opens, tt.closes)
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr, "%s–%s", tt.opens, tt.closes)
		assert.Equal(t, "clinic_hours_no_overlap", pgErr.ConstraintName)
	}
}
