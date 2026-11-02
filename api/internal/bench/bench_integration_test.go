//go:build integration

package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Cada benchmark passa pelo router real (server.New): middlewares, auth,
// handler, service, repository e Postgres. Rode com `make -C api bench`
// (docs/benchmarks.md).

// request faz uma chamada HTTP e falha o benchmark se o status não for o
// esperado: um benchmark que mede só respostas de erro não mede nada.
func (d *dataset) request(b *testing.B, method, path, token, body string, want int) *httptest.ResponseRecorder {
	b.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	d.api.ServeHTTP(w, r)
	if w.Code != want {
		b.Fatalf("%s %s: status %d, esperado %d: %s", method, path, w.Code, want, w.Body.String())
	}
	return w
}

func decodeInto(w *httptest.ResponseRecorder, want int, dst any) error {
	if w.Code != want {
		return fmt.Errorf("status %d, esperado %d: %s", w.Code, want, w.Body.String())
	}
	return json.Unmarshal(w.Body.Bytes(), dst)
}

// get roda um GET por iteração, percorrendo paths em rodízio.
func (d *dataset) get(b *testing.B, token string, paths []string) {
	b.Helper()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.request(b, "GET", paths[i%len(paths)], token, "", http.StatusOK)
	}
}

// rows confere, fora da medição, quantos itens a primeira chamada devolve.
func (d *dataset) rows(b *testing.B, token, path string, want int) {
	b.Helper()
	var out struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := decodeInto(d.request(b, "GET", path, token, "", http.StatusOK), http.StatusOK, &out); err != nil {
		b.Fatal(err)
	}
	if len(out.Data) != want {
		b.Fatalf("%s: %d itens, esperado %d (dataset mudou?)", path, len(out.Data), want)
	}
}

// agendaPaths devolve n URLs de agenda de span dias cada, andando span dias
// a partir de benchDay, para a medição não repetir a mesma página do banco.
func agendaPaths(n, span int) []string {
	start, _ := time.Parse("2006-01-02", benchDay)
	paths := make([]string, n)
	for k := range paths {
		from := start.AddDate(0, 0, k*span)
		to := from.AddDate(0, 0, span)
		paths[k] = fmt.Sprintf("/api/v1/appointments?from=%s&to=%s", from.Format(time.RFC3339), to.Format(time.RFC3339))
	}
	return paths
}

// Agenda do dia: 160 consultas (8 dentistas × 20 horários).
func BenchmarkAgendaDay(b *testing.B) {
	d := load(b)
	paths := agendaPaths(30, 1)
	d.rows(b, d.a.Dentist.Token, paths[0], dentists*20)
	d.get(b, d.a.Dentist.Token, paths)
}

// Agenda da semana: 1.120 consultas.
func BenchmarkAgendaWeek(b *testing.B) {
	d := load(b)
	paths := agendaPaths(4, 7)
	d.rows(b, d.a.Dentist.Token, paths[0], dentists*20*7)
	d.get(b, d.a.Dentist.Token, paths)
}

// Listagem paginada de pacientes (5 mil na clínica).
func BenchmarkPatientsList(b *testing.B) {
	d := load(b)
	paths := make([]string, 50)
	for i := range paths {
		paths[i] = fmt.Sprintf("/api/v1/patients?page=%d&page_size=20", 1+i*5)
	}
	d.rows(b, d.a.Reception.Token, paths[0], 20)
	d.get(b, d.a.Reception.Token, paths)
}

// Busca por nome (trigrama + unaccent): "joao" acha "João"; termos de duas
// palavras e fragmentos cobrem seletividades diferentes.
func BenchmarkPatientsSearch(b *testing.B) {
	d := load(b)
	var paths []string
	for _, q := range []string{"joao", "luiza souza", "ribeiro", "mar silv"} {
		paths = append(paths, "/api/v1/patients?page_size=20&q="+strings.ReplaceAll(q, " ", "+"))
	}
	d.rows(b, d.a.Reception.Token, paths[0], 20)
	d.get(b, d.a.Reception.Token, paths)
}

// Relatório de recebimentos: um mês e o ano até aqui, sobre ~6,7 mil
// pagamentos e estornos.
func BenchmarkReportReceived(b *testing.B) {
	d := load(b)
	paths := []string{
		"/api/v1/reports/received?from=2026-03-01&to=2026-03-31",
		"/api/v1/reports/received?from=2026-07-01&to=2026-07-31",
		"/api/v1/reports/received?from=2026-01-01&to=2026-10-31",
	}
	d.get(b, d.a.Admin.Token, paths)
}

// Criação de orçamento com 3 itens (grava orçamento e itens; o número vem
// de max(number)+1 por clínica).
func BenchmarkQuoteCreate(b *testing.B) {
	d := load(b)
	c := &d.a
	bodies := make([]string, 100)
	for i := range bodies {
		item := func(k int) string {
			return fmt.Sprintf(`{"procedure_id":%q,"quantity":%d,"tooth":"%d"}`, c.procedures[(i+k)%len(c.procedures)], 1+k, 11+k)
		}
		bodies[i] = fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"items":[%s,%s,%s]}`,
			c.patients[i*37%len(c.patients)], c.Dentist.ID, item(0), item(1), item(2))
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.request(b, "POST", "/api/v1/quotes", c.Dentist.Token, bodies[i%len(bodies)], http.StatusCreated)
	}
}

// Pagamento em orçamento aceito (trava o orçamento, soma o livro, grava).
// Paga 1 centavo, em rodízio entre os orçamentos com saldo, para nenhum
// quitar durante a medição.
func BenchmarkPayment(b *testing.B) {
	d := load(b)
	c := &d.a
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		body := fmt.Sprintf(`{"quote_id":%q,"method":"pix","amount_cents":1,"paid_at":%q}`,
			c.payableQuotes[i%len(c.payableQuotes)], benchDay)
		d.request(b, "POST", "/api/v1/payments", c.Reception.Token, body, http.StatusCreated)
	}
}

// slot numera as consultas criadas para o benchmark de conclusão; cresce
// entre as chamadas (b.N sobe a cada rodada) para nenhuma colidir no horário.
var slot int

// Conclusão de consulta: muda o status, dá a baixa de estoque da ficha
// técnica e gera a cobrança dos 2 procedimentos feitos, em uma transação.
func BenchmarkAppointmentComplete(b *testing.B) {
	d := load(b)
	c := &d.a
	b.StopTimer()
	ids := d.prepareCompletions(b, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		d.request(b, "POST", "/api/v1/appointments/"+ids[i].String()+"/status", c.Dentist.Token,
			`{"status":"completed"}`, http.StatusOK)
	}
}

// prepareCompletions cria n consultas em atendimento, cada uma com 2
// procedimentos lançados, em 2031 (longe das do dataset).
func (d *dataset) prepareCompletions(b *testing.B, n int) []uuid.UUID {
	b.Helper()
	ctx := context.Background()
	c := &d.a
	first := slot
	slot += n
	created, err := ids(ctx, d.pool, `
insert into appointments (clinic_id, patient_id, dentist_id, room_id, starts_at, ends_at, status)
select $1, ($4::uuid[])[1 + i % cardinality($4::uuid[])], ($2::uuid[])[1 + i % cardinality($2::uuid[])],
  ($3::uuid[])[1 + i % cardinality($3::uuid[])], s, s + interval '30 minutes', 'in_treatment'
from generate_series($5::int, $5::int + $6::int - 1) i,
  lateral (select timestamptz '2031-01-05 11:00+00'
    + (i / cardinality($2::uuid[]) / 20) * interval '1 day'
    + (i / cardinality($2::uuid[]) % 20) * interval '30 minutes' as s) x
order by i
returning id`, c.Clinic.ID, c.dentists, c.rooms, c.patients, first, n)
	if err != nil {
		b.Fatalf("prepare appointments: %v", err)
	}
	if _, err := d.pool.Exec(ctx, `
insert into appointment_procedures (clinic_id, appointment_id, procedure_id, quantity, created_by)
select $1, a.id, ($3::uuid[])[1 + (a.n + k) % cardinality($3::uuid[])], 1, $4
from unnest($2::uuid[]) with ordinality a(id, n), generate_series(0, 1) k`,
		c.Clinic.ID, created, c.procedures, c.Dentist.ID); err != nil {
		b.Fatalf("prepare procedures: %v", err)
	}
	return created
}
