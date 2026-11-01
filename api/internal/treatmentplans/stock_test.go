//go:build integration

package treatmentplans_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stockSetup cria um material com saldo 10 e o põe na ficha técnica da
// manutenção (2 por sessão).
func (c clinic) stockSetup() (materialID string) {
	c.api.t.Helper()
	materialID = c.api.createID("/api/v1/materials", `{"name":"Elástico","unit":"un","min_stock":0}`)
	w := c.api.do("POST", "/api/v1/materials/"+materialID+"/entries", `{"quantity":10}`)
	require.Equal(c.api.t, http.StatusCreated, w.Code, w.Body.String())
	w = c.api.do("PUT", "/api/v1/procedures/"+c.maint+"/materials",
		fmt.Sprintf(`{"items":[{"material_id":%q,"quantity":2}]}`, materialID))
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
	return materialID
}

func (c clinic) balance(materialID string) float64 {
	c.api.t.Helper()
	w := c.api.do("GET", "/api/v1/materials/"+materialID, "")
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
	return decode[struct {
		Balance float64 `json:"balance"`
	}](c.api.t, w).Balance
}

func (c clinic) kinds(materialID string) []string {
	c.api.t.Helper()
	w := c.api.do("GET", "/api/v1/materials/"+materialID+"/movements", "")
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
	var out []string
	for _, m := range decode[[]struct {
		Kind     string  `json:"kind"`
		Quantity float64 `json:"quantity"`
	}](c.api.t, w) {
		out = append(out, fmt.Sprintf("%s:%v", m.Kind, m.Quantity))
	}
	return out
}

func TestSessionOnCompletedAppointmentDeductsAndUndoReverses(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	mat := c.stockSetup()
	p := c.activePlan()
	maint := p.Items[3].ID
	appt := c.appointment(c.patient, 0, "completed")
	require.Equal(t, 10.0, c.balance(mat), "concluir sem procedimentos não baixa")

	s := c.api.mustRegister(p.ID, maint, appt)
	assert.Equal(t, 8.0, c.balance(mat))

	require.Equal(t, http.StatusNoContent, c.api.do("DELETE", sessionsPath(p.ID)+"/"+s.ID, "").Code)
	assert.Equal(t, 10.0, c.balance(mat))
	assert.Equal(t, []string{"consumption_reversal:2", "consumption:-2", "purchase:10"}, c.kinds(mat))
}

// completeWith conclui a consulta em atendimento; extra é o trecho JSON de
// materials (corrigidos) ou vazio.
func (c clinic) completeWith(appt, extra string) {
	c.api.t.Helper()
	w := c.api.do("POST", "/api/v1/appointments/"+appt+"/status", `{"status":"completed"`+extra+`}`)
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
}

func (c clinic) manualLine(appt string) {
	c.api.t.Helper()
	w := c.api.do("PUT", "/api/v1/appointments/"+appt+"/procedures",
		fmt.Sprintf(`{"items":[{"procedure_id":%q,"quantity":1}]}`, c.maint))
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
}

func TestSessionBeforeCompletionDeductsOnlyOnce(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	mat := c.stockSetup()
	p := c.activePlan()
	appt := c.appointment(c.patient, 0, "in_treatment")

	s := c.api.mustRegister(p.ID, p.Items[3].ID, appt)
	assert.Equal(t, 10.0, c.balance(mat), "em atendimento não baixa")

	c.completeWith(appt, "")
	assert.Equal(t, 8.0, c.balance(mat), "baixa só na conclusão, sem dobrar")

	// A sessão não baixou nada, então desfazer não estorna nada.
	require.Equal(t, http.StatusNoContent, c.api.do("DELETE", sessionsPath(p.ID)+"/"+s.ID, "").Code)
	assert.Equal(t, 8.0, c.balance(mat))
}

func TestSessionAfterCompletionCoveredByManualLineDoesNotDoubleDeduct(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	mat := c.stockSetup()
	p := c.activePlan()
	appt := c.appointment(c.patient, 0, "in_treatment")
	c.manualLine(appt)
	c.completeWith(appt, "")
	require.Equal(t, 8.0, c.balance(mat))

	s := c.api.mustRegister(p.ID, p.Items[3].ID, appt)
	assert.Equal(t, 8.0, c.balance(mat), "a conclusão já cobriu o procedimento")

	require.Equal(t, http.StatusNoContent, c.api.do("DELETE", sessionsPath(p.ID)+"/"+s.ID, "").Code)
	assert.Equal(t, 8.0, c.balance(mat), "a sessão não baixou, não estorna")
}

func TestSessionAfterCompletionWithCorrectedMaterialsDoesNotDoubleDeduct(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	mat := c.stockSetup()
	p := c.activePlan()
	appt := c.appointment(c.patient, 0, "in_treatment")
	c.manualLine(appt)
	c.completeWith(appt, fmt.Sprintf(`,"materials":[{"material_id":%q,"quantity":3}]`, mat))
	require.Equal(t, 7.0, c.balance(mat))

	s := c.api.mustRegister(p.ID, p.Items[3].ID, appt)
	assert.Equal(t, 7.0, c.balance(mat))
	require.Equal(t, http.StatusNoContent, c.api.do("DELETE", sessionsPath(p.ID)+"/"+s.ID, "").Code)
	assert.Equal(t, 7.0, c.balance(mat))
}

func TestUndoReversesWhatSessionDeductedEvenIfSheetChanged(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	mat := c.stockSetup()
	p := c.activePlan()
	appt := c.appointment(c.patient, 0, "completed")

	s := c.api.mustRegister(p.ID, p.Items[3].ID, appt)
	require.Equal(t, 8.0, c.balance(mat))
	w := c.api.do("PUT", "/api/v1/procedures/"+c.maint+"/materials",
		fmt.Sprintf(`{"items":[{"material_id":%q,"quantity":5}]}`, mat))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	require.Equal(t, http.StatusNoContent, c.api.do("DELETE", sessionsPath(p.ID)+"/"+s.ID, "").Code)
	assert.Equal(t, 10.0, c.balance(mat), "estorna os 2 que a sessão baixou, não os 5 da ficha nova")
}

func TestUndoSessionBeforeCompletionNeverTouchesStock(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	mat := c.stockSetup()
	p := c.activePlan()
	appt := c.appointment(c.patient, 0, "in_treatment")

	s := c.api.mustRegister(p.ID, p.Items[3].ID, appt)
	require.Equal(t, http.StatusNoContent, c.api.do("DELETE", sessionsPath(p.ID)+"/"+s.ID, "").Code)
	assert.Equal(t, []string{"purchase:10"}, c.kinds(mat))
}

func TestSessionOnCompletedAppointmentAllowsNegativeStock(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	mat := c.stockSetup()
	other := c.api.createID("/api/v1/materials", `{"name":"Vazio","unit":"un","min_stock":0}`)
	w := c.api.do("PUT", "/api/v1/procedures/"+c.maint+"/materials",
		fmt.Sprintf(`{"items":[{"material_id":%q,"quantity":2},{"material_id":%q,"quantity":0.5}]}`, mat, other))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	p := c.activePlan()
	appt := c.appointment(c.patient, 0, "completed")

	c.api.mustRegister(p.ID, p.Items[3].ID, appt)
	assert.Equal(t, -0.5, c.balance(other), "o estoque só avisa e aceita fração")
}
