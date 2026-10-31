//go:build integration

package visitcharges_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/treatmentplans"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
	"github.com/jardelkuhnen/odontoluna/api/internal/visitcharges"
)

// A cobrança congela o preço vigente no dia em que nasce (JBK-77): com R$ 200
// até 31/12 e R$ 220 a partir de 01/01, as visitas de 31/12 e de 02/01 saem
// com R$ 200 e R$ 220, e o reajuste não mexe na cobrança já gerada. O relógio
// entra como parâmetro do service.
func TestChargeFreezesThePriceOfTheChargeDate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := f.A
	ctx := t.Context()
	pool := f.env.Pool
	q := db.New(pool)
	patientsSvc := patients.NewService(patients.NewRepository(q))
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	usersSvc := users.NewService(pool, users.NewRepository(q))
	quotesSvc := quotes.NewService(pool, quotes.NewRepository(q), patientsSvc, proceduresSvc, usersSvc)
	apptSvc := appointments.NewService(pool, appointments.NewRepository(q), patientsSvc, rooms.NewService(rooms.NewRepository(q)), usersSvc, proceduresSvc, inventory.NewService(pool, inventory.NewRepository(q), proceduresSvc))
	chargesSvc := visitcharges.NewService(pool, visitcharges.NewRepository(q), patientsSvc)
	plansSvc := treatmentplans.NewService(pool, treatmentplans.NewRepository(q), patientsSvc, proceduresSvc, usersSvc, quotesSvc, apptSvc, chargesSvc)

	clinicID, dentist := c.Clinic.ID, c.Dentist.ID
	planID, itemID := mustUUID(t, c.plan), mustUUID(t, c.maint)
	day := func(s string) time.Time {
		d, err := time.ParseInLocation("2006-01-02 15:04", s, br.SaoPaulo)
		require.NoError(t, err)
		return d
	}
	// Reajuste lançado em 15/12 para valer em 01/01 (a manutenção partiu de R$ 200,00).
	_, err := plansSvc.AddPrice(ctx, clinicID, dentist, planID, itemID, 22000, day("2031-01-01 00:00").UTC(), day("2030-12-15 10:00"))
	require.NoError(t, err)

	before := mustUUID(t, c.appointment(c.patient, "completed"))
	after := mustUUID(t, c.appointment(c.patient, "completed"))
	_, err = plansSvc.RegisterSession(ctx, clinicID, dentist, planID, itemID, before, day("2030-12-31 18:00"))
	require.NoError(t, err)
	_, err = plansSvc.RegisterSession(ctx, clinicID, dentist, planID, itemID, after, day("2031-01-02 10:00"))
	require.NoError(t, err)

	byAppt := map[string]charge{}
	for _, ch := range c.charges("") {
		byAppt[ch.AppointmentID] = ch
	}
	require.Len(t, byAppt, 2)
	assert.EqualValues(t, 20000, byAppt[before.String()].AmountCents)
	assert.Equal(t, "2030-12-31", byAppt[before.String()].ChargeDate)
	assert.EqualValues(t, 22000, byAppt[after.String()].AmountCents)
	assert.Equal(t, "2031-01-02", byAppt[after.String()].ChargeDate)

	// Novo reajuste depois: as cobranças existentes seguem com o valor congelado.
	_, err = plansSvc.AddPrice(ctx, clinicID, dentist, planID, itemID, 25000, day("2031-02-01 00:00").UTC(), day("2031-01-20 10:00"))
	require.NoError(t, err)
	for _, ch := range c.charges("") {
		assert.Equal(t, byAppt[ch.AppointmentID].AmountCents, ch.AmountCents)
	}
}
