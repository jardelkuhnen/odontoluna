//go:build integration

package appointments_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type performed struct {
	ID            string  `json:"id"`
	ProcedureID   string  `json:"procedure_id"`
	ProcedureName string  `json:"procedure_name"`
	PlanItemID    *string `json:"plan_item_id"`
	Quantity      float64 `json:"quantity"`
	CreatedBy     string  `json:"created_by"`
}

func proceduresPath(appointment string) string {
	return "/api/v1/appointments/" + appointment + "/procedures"
}

// procedure cria um procedimento no catálogo da clínica.
func (c clinic) procedure(name string) string {
	c.api.t.Helper()
	cat := c.api.createID("/api/v1/procedure-categories", fmt.Sprintf(`{"name":"Cat %s"}`, name))
	return c.api.createID("/api/v1/procedures", fmt.Sprintf(
		`{"category_id":%q,"name":%q,"price_cents":10000,"duration_minutes":30}`, cat, name))
}

func items(entries ...string) string {
	out := ""
	for i, e := range entries {
		if i > 0 {
			out += ","
		}
		out += e
	}
	return `{"items":[` + out + `]}`
}

func entry(procedure string, quantity float64) string {
	return fmt.Sprintf(`{"procedure_id":%q,"quantity":%v}`, procedure, quantity)
}

func TestProceduresReplaceAndList(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	a := c.create(0, 30)
	p1, p2 := c.procedure("Limpeza"), c.procedure("Flúor")

	// Começa vazio.
	w := c.api.do("GET", proceduresPath(a.ID), "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Empty(t, decode[[]performed](t, w))

	// A recepção também lança; a quantidade aceita duas casas.
	w = c.api.as(c.Reception).do("PUT", proceduresPath(a.ID), items(entry(p1, 1), entry(p2, 2.5)))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := decode[[]performed](t, w)
	require.Len(t, got, 2)
	assert.Equal(t, p1, got[0].ProcedureID)
	assert.Equal(t, "Limpeza", got[0].ProcedureName)
	assert.Equal(t, 2.5, got[1].Quantity)
	assert.Nil(t, got[0].PlanItemID)
	assert.Equal(t, c.Reception.ID.String(), got[0].CreatedBy)

	// PUT troca a lista inteira.
	w = c.api.as(c.Dentist).do("PUT", proceduresPath(a.ID), items(entry(p2, 1)))
	require.Equal(t, http.StatusOK, w.Code)
	got = decode[[]performed](t, w)
	require.Len(t, got, 1)
	assert.Equal(t, p2, got[0].ProcedureID)

	// Lista vazia limpa.
	w = c.api.do("PUT", proceduresPath(a.ID), items())
	require.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, decode[[]performed](t, w))
}

func TestProceduresValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := f.A
	a := c.create(0, 30)
	p := c.procedure("Limpeza")
	other := f.B.procedure("Outro")

	tests := []struct {
		name   string
		body   string
		status int
		field  string
	}{
		{"zero quantity", items(entry(p, 0)), 422, "items[0].quantity"},
		{"negative quantity", items(entry(p, -1)), 422, "items[0].quantity"},
		{"three decimals", items(entry(p, 1.005)), 422, "items[0].quantity"},
		{"procedure of another clinic", items(entry(other, 1)), 422, "items[0].procedure_id"},
		{"unknown procedure", items(entry("00000000-0000-0000-0000-000000000000", 1)), 422, "items[0].procedure_id"},
		{"bad uuid", `{"items":[{"procedure_id":"x","quantity":1}]}`, 422, ""},
		{"malformed", `{`, 400, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := c.api.do("PUT", proceduresPath(a.ID), tt.body)
			require.Equal(t, tt.status, w.Code, w.Body.String())
			if tt.field != "" {
				assert.Contains(t, errorBody(t, w).Fields, tt.field)
			}
		})
	}
	w := c.api.do("GET", proceduresPath(a.ID), "")
	assert.Empty(t, decode[[]performed](t, w), "nada foi gravado")
}

func TestProceduresLockedWhenAppointmentIsFinal(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.procedure("Limpeza")

	for i, final := range []string{"completed", "cancelled", "no_show"} {
		a := c.create(i*60, i*60+30)
		// Em atendimento ainda aceita.
		for _, st := range []string{"confirmed", "checked_in", "in_treatment"} {
			require.Equal(t, http.StatusOK, c.setStatus(a.ID, st).Code)
			if final == "cancelled" || final == "no_show" {
				break
			}
		}
		if final == "completed" {
			assert.Equal(t, http.StatusOK, c.api.do("PUT", proceduresPath(a.ID), items(entry(p, 1))).Code, "em atendimento")
		}
		require.Equal(t, http.StatusOK, c.setStatus(a.ID, final).Code, final)
		w := c.api.do("PUT", proceduresPath(a.ID), items(entry(p, 1)))
		assert.Equal(t, http.StatusConflict, w.Code, final+": "+w.Body.String())
		// Leitura continua.
		assert.Equal(t, http.StatusOK, c.api.do("GET", proceduresPath(a.ID), "").Code, final)
	}
}

func TestProceduresTenantIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A.create(0, 30)
	p := f.A.procedure("Limpeza")
	require.Equal(t, http.StatusOK, f.A.api.do("PUT", proceduresPath(a.ID), items(entry(p, 1))).Code)

	b := f.B.api
	assert.Equal(t, http.StatusNotFound, b.do("GET", proceduresPath(a.ID), "").Code)
	assert.Equal(t, http.StatusNotFound, b.do("PUT", proceduresPath(a.ID), items(entry(f.B.procedure("X"), 1))).Code)
	assert.Equal(t, http.StatusNotFound, b.do("GET", proceduresPath("nao-e-uuid"), "").Code)
	assert.Equal(t, http.StatusUnauthorized, api{t: t, h: b.h}.do("GET", proceduresPath(a.ID), "").Code)

	// A lista da A não mudou.
	w := f.A.api.do("GET", proceduresPath(a.ID), "")
	assert.Len(t, decode[[]performed](t, w), 1)
}
