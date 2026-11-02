//go:build integration

package bench

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

// Dataset determinístico: nada aleatório nos dados (só os UUIDs e o CNPJ
// que o testutil sorteia), então duas execuções têm o mesmo volume e a
// mesma distribuição. A clínica A é a medida; a B existe para provar que o
// filtro por clinic_id vale em volume (verifyIsolation).
const (
	dentists = 8 // dentistas e salas por clínica: 1 consulta por dentista a cada 30 min

	// Datas fixas, nunca relativas a hoje: a agenda de um dia tem sempre o
	// mesmo número de consultas, em qualquer dia que o benchmark rode.
	benchDay = "2026-10-13"
)

type scale struct{ patients, appointments, quotes int }

var (
	scaleA = scale{patients: 5000, appointments: 50000, quotes: 6000}
	scaleB = scale{patients: 500, appointments: 5000, quotes: 600}
)

// clinic são os ids da clínica semeada que os benchmarks usam.
type clinic struct {
	testutil.Tenant
	dentists   []uuid.UUID
	rooms      []uuid.UUID
	patients   []uuid.UUID
	procedures []uuid.UUID
	// payableQuotes são orçamentos aceitos com saldo devedor.
	payableQuotes []uuid.UUID
}

type dataset struct {
	pool *pgxpool.Pool
	api  http.Handler
	a, b clinic
}

var (
	dataOnce sync.Once
	data     *dataset
	dataErr  error
)

// dataset semeia o banco na primeira chamada do processo e reaproveita nas
// seguintes, inclusive entre as repetições de -count.
func load(b *testing.B) *dataset {
	b.Helper()
	dataOnce.Do(func() { data, dataErr = seed(b) })
	if dataErr != nil {
		b.Fatalf("dataset: %v", dataErr)
	}
	return data
}

func seed(b *testing.B) (*dataset, error) {
	ctx := context.Background()
	pool, err := testutil.NewSharedDB(ctx)
	if err != nil {
		return nil, err
	}
	d := &dataset{pool: pool}
	d.api = server.New(testutil.Config(), logging.New(io.Discard), pool, &mail.FakeSender{})
	for _, c := range []struct {
		dst *clinic
		sc  scale
	}{{&d.a, scaleA}, {&d.b, scaleB}} {
		c.dst.Tenant = testutil.NewTenant(b, pool)
		if err := seedClinic(ctx, b, pool, c.dst, c.sc); err != nil {
			return nil, err
		}
	}
	if _, err := pool.Exec(ctx, "analyze"); err != nil {
		return nil, err
	}
	if err := d.verifyIsolation(); err != nil {
		return nil, err
	}
	return d, nil
}

func ids(ctx context.Context, pool *pgxpool.Pool, query string, args ...any) ([]uuid.UUID, error) {
	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func seedClinic(ctx context.Context, b *testing.B, pool *pgxpool.Pool, c *clinic, sc scale) error {
	id := c.Clinic.ID
	c.dentists = append(c.dentists, c.Dentist.ID)
	for len(c.dentists) < dentists {
		c.dentists = append(c.dentists, testutil.NewUser(b, pool, id, auth.Dentist).ID)
	}
	exec := func(name, sql string, args ...any) error {
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			return fmt.Errorf("seed %s: %w", name, err)
		}
		return nil
	}
	for _, st := range []struct {
		name, sql string
		args      []any
	}{
		{"rooms", sqlRooms, []any{id, dentists}},
		{"patients", sqlPatients, []any{id, sc.patients}},
		{"category", sqlCategory, []any{id}},
		{"procedures", sqlProcedures, []any{id}},
		{"materials", sqlMaterials, []any{id}},
		{"tech sheet", sqlTechSheet, []any{id}},
		{"stock", sqlStock, []any{id, c.Admin.ID}},
	} {
		if err := exec(st.name, st.sql, st.args...); err != nil {
			return err
		}
	}
	var err error
	if c.rooms, err = ids(ctx, pool, "select id from rooms where clinic_id = $1 order by position", id); err != nil {
		return err
	}
	if c.patients, err = ids(ctx, pool, "select id from patients where clinic_id = $1 order by cpf", id); err != nil {
		return err
	}
	if c.procedures, err = ids(ctx, pool, "select id from procedures where clinic_id = $1 order by code", id); err != nil {
		return err
	}
	for _, st := range []struct {
		name, sql string
		args      []any
	}{
		{"appointments", sqlAppointments, []any{id, c.dentists, c.rooms, c.patients, sc.appointments}},
		{"history procedures", sqlHistoryProcedures, []any{id, c.dentists[0]}},
		{"history charges", sqlHistoryCharges, []any{id}},
		{"history stock", sqlHistoryStock, []any{id, c.Admin.ID}},
		{"quotes", sqlQuotes, []any{id, c.dentists, c.patients, sc.quotes}},
		{"payments", sqlPaymentsFirst, []any{id, c.Reception.ID}},
		{"payments rest", sqlPaymentsRest, []any{id, c.Reception.ID}},
		{"refunds", sqlRefunds, []any{id, c.Reception.ID}},
	} {
		if err := exec(st.name, st.sql, st.args...); err != nil {
			return err
		}
	}
	// Orçamento com número múltiplo de 10 foi quitado pelo seed.
	c.payableQuotes, err = ids(ctx, pool, "select id from quotes where clinic_id = $1 and number % 10 <> 0 order by number", id)
	return err
}

// verifyIsolation confere, pela API, que a clínica A só enxerga o que é
// dela: contagens exatas e 404 em recurso da B.
func (d *dataset) verifyIsolation() error {
	var list struct {
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	for _, c := range []struct {
		name string
		cl   *clinic
		want int
	}{{"A", &d.a, scaleA.patients}, {"B", &d.b, scaleB.patients}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/v1/patients?page_size=1", nil)
		r.Header.Set("Authorization", "Bearer "+c.cl.Reception.Token)
		d.api.ServeHTTP(w, r)
		list.Meta.Total = 0
		if err := decodeInto(w, http.StatusOK, &list); err != nil {
			return err
		}
		if list.Meta.Total != c.want {
			return fmt.Errorf("clínica %s lista %d pacientes, esperado %d", c.name, list.Meta.Total, c.want)
		}
	}
	// Recurso da B pedido com o token da A: 404, nunca o dado.
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/patients/"+d.b.patients[0].String(), nil)
	r.Header.Set("Authorization", "Bearer "+d.a.Reception.Token)
	d.api.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		return fmt.Errorf("paciente da B com token da A: status %d, esperado 404", w.Code)
	}
	return nil
}
