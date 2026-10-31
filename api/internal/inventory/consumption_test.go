//go:build integration

package inventory_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// visit é uma consulta em atendimento com procedimentos lançados.
type visit struct {
	c  clinic
	id string
}

var visitBase = time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC)

// startVisit agenda uma consulta e a leva até em atendimento.
func (c clinic) startVisit(slot int) visit {
	c.api.t.Helper()
	patient := c.api.createID("/api/v1/patients", `{"full_name":"Ana"}`)
	room := c.api.createID("/api/v1/rooms", fmt.Sprintf(`{"name":"Sala %d","color":"#3366ff"}`, slot))
	from := visitBase.Add(time.Duration(slot) * time.Hour)
	id := c.api.createID("/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
		patient, c.Dentist.ID, room, from.Format(time.RFC3339), from.Add(30*time.Minute).Format(time.RFC3339)))
	v := visit{c: c, id: id}
	v.status("checked_in", "")
	v.status("in_treatment", "")
	return v
}

func (v visit) status(to, extra string) *httptest.ResponseRecorder {
	v.c.api.t.Helper()
	body := fmt.Sprintf(`{"status":%q%s}`, to, extra)
	return v.c.api.as(v.c.Dentist).do("POST", "/api/v1/appointments/"+v.id+"/status", body)
}

func (v visit) done(procedure string, qty float64) {
	v.c.api.t.Helper()
	w := v.c.api.as(v.c.Reception).do("PUT", "/api/v1/appointments/"+v.id+"/procedures",
		fmt.Sprintf(`{"items":[{"procedure_id":%q,"quantity":%v}]}`, procedure, qty))
	require.Equal(v.c.api.t, http.StatusOK, w.Code, w.Body.String())
}

func (v visit) kinds(material string) []string {
	v.c.api.t.Helper()
	w := v.c.api.do("GET", "/api/v1/materials/"+material+"/movements", "")
	require.Equal(v.c.api.t, http.StatusOK, w.Code)
	var out []string
	for _, m := range decode[[]movement](v.c.api.t, w) {
		out = append(out, fmt.Sprintf("%s:%v", m.Kind, m.Quantity))
	}
	return out
}

func (c clinic) sheet(procedure string, items ...string) {
	c.api.t.Helper()
	body := `{"items":[`
	for i, it := range items {
		if i > 0 {
			body += ","
		}
		body += it
	}
	w := c.api.do("PUT", "/api/v1/procedures/"+procedure+"/materials", body+`]}`)
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
}

func item(material string, qty float64) string {
	return fmt.Sprintf(`{"material_id":%q,"quantity":%v}`, material, qty)
}

func TestCompleteDeductsStockFromSheet(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	proc := c.procedure("Manutenção")
	elastic, gloves := c.material("Elástico", 0), c.material("Luvas", 0)
	c.receive(elastic, 10)
	c.receive(gloves, 5)
	c.sheet(proc, item(elastic, 2), item(gloves, 1))

	v := c.startVisit(0)
	v.done(proc, 1)

	// A baixa prevista mostra a ficha vezes a quantidade feita.
	w := c.api.do("GET", "/api/v1/appointments/"+v.id+"/materials", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	exp := decode[[]usage](t, w)
	require.Len(t, exp, 2)
	assert.Equal(t, "Elástico", exp[0].MaterialName)
	assert.Equal(t, 2.0, exp[0].Quantity)

	// Nada baixa antes de concluir.
	assert.Equal(t, 10.0, c.get(elastic).Balance)

	require.Equal(t, http.StatusOK, v.status("completed", "").Code)
	assert.Equal(t, 8.0, c.get(elastic).Balance)
	assert.Equal(t, 4.0, c.get(gloves).Balance)
	assert.Equal(t, []string{"consumption:-2", "purchase:10"}, v.kinds(elastic))
}

func TestCompleteSumsSameMaterialAndFractions(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p1, p2 := c.procedure("Restauração"), c.procedure("Limpeza")
	resin, gloves := c.material("Resina", 0), c.material("Luvas", 0)
	c.receive(resin, 20)
	c.receive(gloves, 10)
	c.sheet(p1, item(resin, 1.5), item(gloves, 1))
	c.sheet(p2, item(gloves, 1))

	v := c.startVisit(0)
	// Dois lançamentos: 2 faces de restauração + 1 limpeza.
	w := c.api.do("PUT", "/api/v1/appointments/"+v.id+"/procedures",
		fmt.Sprintf(`{"items":[{"procedure_id":%q,"quantity":2},{"procedure_id":%q,"quantity":1}]}`, p1, p2))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	require.Equal(t, http.StatusOK, v.status("completed", "").Code)
	assert.Equal(t, 17.0, c.get(resin).Balance) // 2 × 1,5
	assert.Equal(t, 7.0, c.get(gloves).Balance) // 2 × 1 + 1 × 1, numa baixa só
	assert.Len(t, v.kinds(gloves), 2)
}

func TestCompleteWithCorrectionReplacesSheet(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	proc := c.procedure("Manutenção")
	elastic, gloves := c.material("Elástico", 0), c.material("Luvas", 0)
	c.receive(elastic, 10)
	c.receive(gloves, 5)
	c.sheet(proc, item(elastic, 2), item(gloves, 1))

	v := c.startVisit(0)
	v.done(proc, 1)

	// Correção: 3 elásticos e nenhuma luva. Substitui a ficha inteira.
	require.Equal(t, http.StatusOK, v.status("completed", fmt.Sprintf(`,"materials":[%s]`, item(elastic, 3))).Code)
	assert.Equal(t, 7.0, c.get(elastic).Balance)
	assert.Equal(t, 5.0, c.get(gloves).Balance)

	// Correção vazia: concluir sem baixa.
	v2 := c.startVisit(1)
	v2.done(proc, 1)
	require.Equal(t, http.StatusOK, v2.status("completed", `,"materials":[]`).Code)
	assert.Equal(t, 7.0, c.get(elastic).Balance)
}

func TestCompleteWithoutSheetOrProceduresDoesNotDeduct(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	proc := c.procedure("Consulta")
	gloves := c.material("Luvas", 0)
	c.receive(gloves, 5)

	// Sem procedimentos lançados.
	v := c.startVisit(0)
	require.Equal(t, http.StatusOK, v.status("completed", "").Code)
	// Procedimento sem ficha técnica.
	v2 := c.startVisit(1)
	v2.done(proc, 3)
	require.Equal(t, http.StatusOK, v2.status("completed", "").Code)

	assert.Equal(t, 5.0, c.get(gloves).Balance)
	assert.Equal(t, []string{"purchase:5"}, v.kinds(gloves))
}

// O estoque é só aviso: a consulta conclui e o saldo fica negativo.
func TestCompleteWithInsufficientStockGoesNegative(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	proc := c.procedure("Manutenção")
	elastic := c.material("Elástico", 5)
	c.receive(elastic, 1)
	c.sheet(proc, item(elastic, 2))

	v := c.startVisit(0)
	v.done(proc, 1)
	require.Equal(t, http.StatusOK, v.status("completed", "").Code)

	m := c.get(elastic)
	assert.Equal(t, -1.0, m.Balance)
	assert.True(t, m.BelowMin)
	w := c.api.do("GET", "/api/v1/materials?below_min=true", "")
	list := decode[[]material](t, w)
	require.Len(t, list, 1)
	assert.Equal(t, -1.0, list[0].Balance)

	// Mínimo 0 só alerta no negativo.
	zero := c.material("Sugador", 0)
	assert.False(t, c.get(zero).BelowMin)
}

func TestCancelledAndNoShowDoNotDeduct(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	proc := c.procedure("Manutenção")
	elastic := c.material("Elástico", 0)
	c.receive(elastic, 10)
	c.sheet(proc, item(elastic, 2))

	for i, final := range []string{"cancelled", "no_show"} {
		patient := c.api.createID("/api/v1/patients", `{"full_name":"Ana"}`)
		room := c.api.createID("/api/v1/rooms", fmt.Sprintf(`{"name":"S%d","color":"#3366ff"}`, i))
		from := visitBase.Add(time.Duration(i) * time.Hour)
		id := c.api.createID("/api/v1/appointments", fmt.Sprintf(
			`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`, patient, c.Dentist.ID, room,
			from.Format(time.RFC3339), from.Add(time.Hour).Format(time.RFC3339)))
		w := c.api.do("POST", "/api/v1/appointments/"+id+"/status", fmt.Sprintf(`{"status":%q}`, final))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	}
	assert.Equal(t, 10.0, c.get(elastic).Balance)
	assert.Equal(t, []string{"purchase:10"}, (visit{c: c}).kinds(elastic))
}

func TestReopenReversesAndRecompletingDeductsAgain(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	proc := c.procedure("Manutenção")
	elastic := c.material("Elástico", 0)
	c.receive(elastic, 10)
	c.sheet(proc, item(elastic, 2))

	v := c.startVisit(0)
	v.done(proc, 1)
	require.Equal(t, http.StatusOK, v.status("completed", fmt.Sprintf(`,"materials":[%s]`, item(elastic, 3))).Code)
	assert.Equal(t, 7.0, c.get(elastic).Balance)

	// Reabrir: só admin e dentista.
	reopen := "/api/v1/appointments/" + v.id + "/reopen"
	assert.Equal(t, http.StatusForbidden, c.api.as(c.Reception).do("POST", reopen, "").Code)
	w := c.api.as(c.Dentist).do("POST", reopen, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "in_treatment", decode[appointmentStatus](t, w).Status)
	assert.Equal(t, 10.0, c.get(elastic).Balance)
	assert.Equal(t, []string{"consumption_reversal:3", "consumption:-3", "purchase:10"}, v.kinds(elastic))

	// Só consulta concluída reabre (409); a lista de procedimentos volta a ser editável.
	assert.Equal(t, http.StatusConflict, c.api.do("POST", reopen, "").Code)
	v.done(proc, 2)

	// Concluir de novo dá uma baixa nova, pela ficha.
	require.Equal(t, http.StatusOK, v.status("completed", "").Code)
	assert.Equal(t, 6.0, c.get(elastic).Balance)
	assert.Len(t, v.kinds(elastic), 4)

	// Reabrir de novo estorna só a baixa vigente.
	require.Equal(t, http.StatusOK, c.api.do("POST", reopen, "").Code)
	assert.Equal(t, 10.0, c.get(elastic).Balance)
}

type appointmentStatus struct {
	Status string `json:"status"`
}

func TestMaterialsOnlyAcceptedOnCompletion(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	elastic := c.material("Elástico", 0)
	patient := c.api.createID("/api/v1/patients", `{"full_name":"Ana"}`)
	room := c.api.createID("/api/v1/rooms", `{"name":"S","color":"#3366ff"}`)
	id := c.api.createID("/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`, patient, c.Dentist.ID, room,
		visitBase.Format(time.RFC3339), visitBase.Add(time.Hour).Format(time.RFC3339)))

	w := c.api.do("POST", "/api/v1/appointments/"+id+"/status", fmt.Sprintf(`{"status":"confirmed","materials":[%s]}`, item(elastic, 1)))
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	_, fields := errorOf(t, w)
	assert.Contains(t, fields, "materials")

	// Material de outra clínica / inexistente na conclusão: 422 e a consulta não conclui.
	v := c.startVisit(5)
	w = v.status("completed", `,"materials":[{"material_id":"00000000-0000-0000-0000-000000000001","quantity":1}]`)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	w = c.api.do("GET", "/api/v1/appointments/"+v.id, "")
	assert.Equal(t, "in_treatment", decode[appointmentStatus](t, w).Status)

	// Quantidade inválida.
	w = v.status("completed", fmt.Sprintf(`,"materials":[{"material_id":%q,"quantity":1.2345}]`, elastic))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
}

func TestAppointmentMaterialsIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.A, f.B
	proc := a.procedure("Manutenção")
	elastic := a.material("Elástico", 0)
	a.receive(elastic, 10)
	a.sheet(proc, item(elastic, 2))
	v := a.startVisit(0)
	v.done(proc, 1)
	require.Equal(t, http.StatusOK, v.status("completed", "").Code)

	// A clínica B não vê a baixa prevista nem reabre a consulta da A.
	assert.Equal(t, http.StatusNotFound, b.api.do("GET", "/api/v1/appointments/"+v.id+"/materials", "").Code)
	assert.Equal(t, http.StatusNotFound, b.api.do("POST", "/api/v1/appointments/"+v.id+"/reopen", "").Code)
	assert.Equal(t, 8.0, a.get(elastic).Balance)
}

// A baixa soma a ficha com frações de três casas sem perder precisão.
func TestCompleteDeductsThreeDecimalQuantities(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	proc := c.procedure("Restauração")
	resin := c.material("Resina", 0)
	c.receive(resin, 10)
	c.sheet(proc, item(resin, 0.125))

	v := c.startVisit(0)
	v.done(proc, 3)
	require.Equal(t, http.StatusOK, v.status("completed", "").Code)
	assert.Equal(t, 9.625, c.get(resin).Balance) // 3 × 0,125

	// Correção também aceita três casas.
	v2 := c.startVisit(1)
	v2.done(proc, 1)
	require.Equal(t, http.StatusOK, v2.status("completed", fmt.Sprintf(`,"materials":[%s]`, item(resin, 0.375))).Code)
	assert.Equal(t, 9.25, c.get(resin).Balance)
}
