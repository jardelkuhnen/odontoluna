//go:build integration

package visitcharges_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (c clinic) reopen(appt string) *httptest.ResponseRecorder {
	return c.api.do("POST", "/api/v1/appointments/"+appt+"/reopen", "")
}

// stock monta um material com saldo e a ficha técnica da manutenção, para
// conferir que reabrir é uma transação só: estoque e cobrança andam juntos.
func (c clinic) stock(units float64) (material string) {
	c.api.t.Helper()
	material = c.api.createID("/api/v1/materials", `{"name":"Elástico","unit":"un"}`)
	c.api.must("POST", "/api/v1/materials/"+material+"/entries", fmt.Sprintf(`{"quantity":%v}`, units), http.StatusCreated)
	list := decode[[]struct {
		ID string `json:"id"`
	}](c.api.t, c.api.must("GET", "/api/v1/procedures?q=Manuten", "", http.StatusOK))
	require.Len(c.api.t, list, 1)
	c.api.must("PUT", "/api/v1/procedures/"+list[0].ID+"/materials",
		fmt.Sprintf(`{"items":[{"material_id":%q,"quantity":2}]}`, material), http.StatusOK)
	return material
}

func (c clinic) balance(material string) float64 {
	c.api.t.Helper()
	return decode[struct {
		Balance float64 `json:"balance"`
	}](c.api.t, c.api.must("GET", "/api/v1/materials/"+material, "", http.StatusOK)).Balance
}

func TestReopenCancelsUnpaidChargeAndReturnsStock(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	material := c.stock(10)
	appt := c.appointment(c.patient, "in_treatment")
	c.mustRegister(appt)
	c.complete(appt)
	require.Len(t, c.charges("?status=open"), 1)
	assert.Equal(t, 8.0, c.balance(material))

	w := c.reopen(appt)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "in_treatment", decode[struct{ Status string }](t, w).Status)
	// A cobrança foi cancelada e o estoque voltou, na mesma operação.
	assert.Empty(t, c.charges("?status=open"))
	cancelled := c.charges("?status=cancelled")
	require.Len(t, cancelled, 1)
	require.NotNil(t, cancelled[0].CancelReason)
	assert.Equal(t, "Consulta reaberta", *cancelled[0].CancelReason)
	assert.Equal(t, 10.0, c.balance(material))

	// Concluir de novo gera cobrança e baixa novas.
	c.complete(appt)
	assert.Len(t, c.charges("?status=open"), 1)
	assert.Equal(t, 8.0, c.balance(material))
}

func TestReopenWithPaidChargeIsRejectedAndChangesNothing(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	material := c.stock(10)
	ch, _, appt := c.visit()
	paid := decode[payment](t, c.must201(c.pay(ch.ID, 20000, "pix")))

	w := c.reopen(appt)
	require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "estorne o pagamento antes")
	// Nada mudou: consulta concluída, cobrança paga, estoque baixado.
	got := decode[struct{ Status string }](t, c.api.must("GET", "/api/v1/appointments/"+appt, "", http.StatusOK))
	assert.Equal(t, "completed", got.Status)
	assert.Equal(t, "paid", c.get(ch.ID).Status)
	assert.Equal(t, 8.0, c.balance(material))

	// Estornado o pagamento, reabrir funciona e cancela a cobrança.
	c.api.must("POST", "/api/v1/payments/"+paid.ID+"/refund", `{"amount_cents":20000,"reason":"Visita reaberta"}`, http.StatusCreated)
	c.api.must("POST", "/api/v1/appointments/"+appt+"/reopen", "", http.StatusOK)
	assert.Equal(t, "cancelled", c.get(ch.ID).Status)
	assert.Equal(t, 10.0, c.balance(material))
}

func TestReopenWithoutMaintenanceKeepsOtherChargesAndOnlyAdminOrDentist(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := f.A
	appt := c.appointment(c.patient, "completed")
	// Recepção não reabre; a clínica B não vê a consulta.
	assert.Equal(t, http.StatusForbidden, c.api.as(c.Reception).do("POST", "/api/v1/appointments/"+appt+"/reopen", "").Code)
	assert.Equal(t, http.StatusNotFound, f.B.api.do("POST", "/api/v1/appointments/"+appt+"/reopen", "").Code)
	// Consulta sem sessão: reabre sem cobrança nenhuma.
	require.Equal(t, http.StatusOK, c.api.as(c.Dentist).do("POST", "/api/v1/appointments/"+appt+"/reopen", "").Code)
	assert.Empty(t, c.charges(""))
}
