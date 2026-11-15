//go:build integration

package payables_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/payables"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

var pdfBytes = append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("x"), 100)...)

type payable struct {
	ID          string  `json:"id"`
	Description string  `json:"description"`
	Supplier    *string `json:"supplier"`
	Category    string  `json:"category"`
	AmountCents int64   `json:"amount_cents"`
	DueDate     string  `json:"due_date"`
	Method      *string `json:"method"`
	Recurrence  string  `json:"recurrence"`
	Notes       *string `json:"notes"`
	Status      string  `json:"status"`
	Days        int     `json:"days"`
	PaidAt      *string `json:"paid_at"`
	PaidBy      *string `json:"paid_by"`
	PreviousID  *string `json:"previous_id"`
	Attachment  *struct {
		Name        string `json:"name"`
		ContentType string `json:"content_type"`
		SizeBytes   int64  `json:"size_bytes"`
	} `json:"attachment"`
}

type group struct {
	Count      int64 `json:"count"`
	TotalCents int64 `json:"total_cents"`
}

type summary struct {
	OverdueCount      int64 `json:"overdue_count"`
	OverdueCents      int64 `json:"overdue_cents"`
	DueTodayCents     int64 `json:"due_today_cents"`
	Next7DaysCents    int64 `json:"next_7_days_cents"`
	PaidMonthCents    int64 `json:"paid_month_cents"`
	PlannedMonthCents int64 `json:"planned_month_cents"`
	Groups            struct {
		Overdue  group `json:"overdue"`
		DueToday group `json:"due_today"`
		Upcoming group `json:"upcoming"`
		Paid     group `json:"paid"`
	} `json:"groups"`
	ByCategory []struct {
		Category   string `json:"category"`
		TotalCents int64  `json:"total_cents"`
	} `json:"by_category"`
}

type fixture struct {
	t   *testing.T
	env testutil.Clinics
	h   http.Handler
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	env := testutil.TwoClinics(t)
	cfg := testutil.ConfigWithStorage(t)
	return fixture{t: t, env: env, h: server.New(cfg, logging.New(io.Discard), env.Pool, &mail.FakeSender{})}
}

func (f fixture) do(token, method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct{ Data T }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Data
}

// today é a data de hoje em São Paulo; day(n) é hoje + n dias, no formato da API.
var today = payables.Today(time.Now())

func day(n int) string { return today.AddDate(0, 0, n).Format("2006-01-02") }

func (f fixture) admin() string { return f.env.A.Admin.Token }

func body(fields map[string]any) string {
	b, _ := json.Marshal(fields)
	return string(b)
}

// create cria uma conta (descrição, categoria, valor e vencimento) e exige 201.
func (f fixture) create(token, description, category string, cents int64, due string, extra ...map[string]any) payable {
	f.t.Helper()
	fields := map[string]any{"description": description, "category": category, "amount_cents": cents, "due_date": due}
	for _, e := range extra {
		for k, v := range e {
			fields[k] = v
		}
	}
	w := f.do(token, "POST", "/api/v1/payables", body(fields))
	require.Equal(f.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[payable](f.t, w)
}

func (f fixture) pay(token, id string) payable {
	f.t.Helper()
	w := f.do(token, "POST", "/api/v1/payables/"+id+"/pay", "")
	require.Equal(f.t, http.StatusOK, w.Code, w.Body.String())
	return decode[payable](f.t, w)
}

func (f fixture) list(token, query string) ([]payable, int64) {
	f.t.Helper()
	w := f.do(token, "GET", "/api/v1/payables?"+query, "")
	require.Equal(f.t, http.StatusOK, w.Code, w.Body.String())
	var env struct {
		Data []payable
		Meta struct{ Total int64 }
	}
	require.NoError(f.t, json.Unmarshal(w.Body.Bytes(), &env))
	return env.Data, env.Meta.Total
}

func descriptions(ps []payable) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Description
	}
	return out
}

func TestRolesAndAuth(t *testing.T) {
	f := newFixture(t)
	id := uuid.NewString()
	endpoints := []struct{ method, path, body string }{
		{"GET", "/api/v1/payables", ""},
		{"GET", "/api/v1/payables/summary", ""},
		{"GET", "/api/v1/payables/export", ""},
		{"POST", "/api/v1/payables", `{"description":"x","category":"rent","amount_cents":1,"due_date":"2026-11-20"}`},
		{"GET", "/api/v1/payables/" + id, ""},
		{"PATCH", "/api/v1/payables/" + id, `{"description":"y"}`},
		{"DELETE", "/api/v1/payables/" + id, ""},
		{"POST", "/api/v1/payables/" + id + "/pay", ""},
		{"POST", "/api/v1/payables/" + id + "/unpay", ""},
		{"POST", "/api/v1/payables/" + id + "/attachment", `{"name":"a.pdf","content_type":"application/pdf","size_bytes":10}`},
		{"POST", "/api/v1/payables/" + id + "/attachment/confirm", ""},
		{"GET", "/api/v1/payables/" + id + "/attachment", ""},
	}
	for _, e := range endpoints {
		t.Run(e.method+" "+e.path, func(t *testing.T) {
			assert.Equal(t, http.StatusUnauthorized, f.do("", e.method, e.path, e.body).Code, "sem token")
			assert.Equal(t, http.StatusForbidden, f.do(f.env.A.Dentist.Token, e.method, e.path, e.body).Code, "dentista")
			assert.Equal(t, http.StatusForbidden, f.do(f.env.A.Reception.Token, e.method, e.path, e.body).Code, "recepção")
			// Admin passa pelo papel: o que sobra é 404 (id que não existe) ou sucesso.
			assert.NotEqual(t, http.StatusForbidden, f.do(f.admin(), e.method, e.path, e.body).Code, "admin")
		})
	}
}

func TestIsolation(t *testing.T) {
	f := newFixture(t)
	a := f.create(f.admin(), "Aluguel", "rent", 350000, day(5))
	paid := f.create(f.admin(), "Luz", "utilities", 20000, day(6))
	f.pay(f.admin(), paid.ID)
	b := f.env.B.Admin.Token

	list, total := f.list(b, "status=all&due=all")
	assert.Empty(t, list)
	assert.Zero(t, total)

	w := f.do(b, "GET", "/api/v1/payables/summary?status=all&due=all", "")
	require.Equal(t, http.StatusOK, w.Code)
	s := decode[summary](t, w)
	assert.Zero(t, s.PlannedMonthCents+s.OverdueCents+s.DueTodayCents+s.Next7DaysCents+s.PaidMonthCents+s.OverdueCount)
	assert.Equal(t, group{}, s.Groups.Upcoming)
	assert.Empty(t, s.ByCategory)

	w = f.do(b, "GET", "/api/v1/payables/export?status=all&due=all", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Len(t, readCSV(t, w), 1, "só o cabeçalho")

	for _, e := range []struct{ method, path, body string }{
		{"GET", "/" + a.ID, ""},
		{"PATCH", "/" + a.ID, `{"description":"invadida"}`},
		{"DELETE", "/" + a.ID, ""},
		{"POST", "/" + a.ID + "/pay", ""},
		{"POST", "/" + paid.ID + "/unpay", ""},
		{"POST", "/" + a.ID + "/attachment", `{"name":"a.pdf","content_type":"application/pdf","size_bytes":10}`},
		{"POST", "/" + a.ID + "/attachment/confirm", ""},
		{"GET", "/" + a.ID + "/attachment", ""},
	} {
		w := f.do(b, e.method, "/api/v1/payables"+e.path, e.body)
		assert.Equal(t, http.StatusNotFound, w.Code, e.method+" "+e.path)
	}

	// Nada da clínica A mudou.
	got := decode[payable](t, f.do(f.admin(), "GET", "/api/v1/payables/"+a.ID, ""))
	assert.Equal(t, "Aluguel", got.Description)
	assert.Nil(t, got.PaidAt)
	assert.NotNil(t, decode[payable](t, f.do(f.admin(), "GET", "/api/v1/payables/"+paid.ID, "")).PaidAt)
}

func TestCreateGetAndValidation(t *testing.T) {
	f := newFixture(t)
	p := f.create(f.admin(), "  Aluguel da sala ", "rent", 350000, day(5), map[string]any{
		"supplier": "Imobiliária Sul", "method": "boleto", "recurrence": "monthly", "notes": "Contrato 12",
	})
	assert.Equal(t, "Aluguel da sala", p.Description)
	assert.Equal(t, "Imobiliária Sul", *p.Supplier)
	assert.Equal(t, "boleto", *p.Method)
	assert.Equal(t, "monthly", p.Recurrence)
	assert.Equal(t, "Contrato 12", *p.Notes)
	assert.Equal(t, int64(350000), p.AmountCents)
	assert.Equal(t, "upcoming", p.Status)
	assert.Equal(t, 5, p.Days)
	assert.Nil(t, p.PaidAt)
	assert.Nil(t, p.Attachment)
	assert.Nil(t, p.PreviousID)

	assert.Equal(t, p, decode[payable](t, f.do(f.admin(), "GET", "/api/v1/payables/"+p.ID, "")))

	min := f.create(f.admin(), "Só o mínimo", "other", 100, day(-1))
	assert.Nil(t, min.Supplier)
	assert.Nil(t, min.Method)
	assert.Equal(t, "none", min.Recurrence)
	assert.Equal(t, "overdue", min.Status)
	assert.Equal(t, 1, min.Days)

	bad := []struct{ name, body, field string }{
		{"sem descrição", `{"category":"rent","amount_cents":1,"due_date":"2026-11-20"}`, "description"},
		{"descrição em branco", `{"description":"  ","category":"rent","amount_cents":1,"due_date":"2026-11-20"}`, "description"},
		{"sem valor", `{"description":"x","category":"rent","due_date":"2026-11-20"}`, "amount_cents"},
		{"valor negativo", `{"description":"x","category":"rent","amount_cents":-5,"due_date":"2026-11-20"}`, "amount_cents"},
		{"sem vencimento", `{"description":"x","category":"rent","amount_cents":1}`, "due_date"},
		{"vencimento inválido", `{"description":"x","category":"rent","amount_cents":1,"due_date":"20/11/2026"}`, "due_date"},
		{"categoria inválida", `{"description":"x","category":"food","amount_cents":1,"due_date":"2026-11-20"}`, "category"},
		{"forma inválida", `{"description":"x","category":"rent","amount_cents":1,"due_date":"2026-11-20","method":"cheque"}`, "method"},
		{"repetição inválida", `{"description":"x","category":"rent","amount_cents":1,"due_date":"2026-11-20","recurrence":"daily"}`, "recurrence"},
	}
	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			w := f.do(f.admin(), "POST", "/api/v1/payables", tt.body)
			require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
			assert.Contains(t, w.Body.String(), `"`+tt.field+`"`)
		})
	}
	assert.Equal(t, http.StatusBadRequest, f.do(f.admin(), "POST", "/api/v1/payables", `{`).Code)
	assert.Equal(t, http.StatusNotFound, f.do(f.admin(), "GET", "/api/v1/payables/não-é-uuid", "").Code)
	assert.Equal(t, http.StatusNotFound, f.do(f.admin(), "GET", "/api/v1/payables/"+uuid.NewString(), "").Code)
}

func TestUpdateAndArchive(t *testing.T) {
	f := newFixture(t)
	p := f.create(f.admin(), "Aluguel", "rent", 100, day(5), map[string]any{
		"supplier": "Imob", "method": "pix", "notes": "obs",
	})

	w := f.do(f.admin(), "PATCH", "/api/v1/payables/"+p.ID, body(map[string]any{
		"description": "Aluguel novo", "amount_cents": 250, "due_date": day(9), "category": "taxes",
		"supplier": "", "method": "", "recurrence": "weekly",
	}))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := decode[payable](t, w)
	assert.Equal(t, "Aluguel novo", got.Description)
	assert.Equal(t, int64(250), got.AmountCents)
	assert.Equal(t, day(9), got.DueDate)
	assert.Equal(t, "taxes", got.Category)
	assert.Nil(t, got.Supplier, "vazio apaga")
	assert.Nil(t, got.Method, "vazio apaga")
	assert.Equal(t, "obs", *got.Notes, "o que não veio fica")
	assert.Equal(t, "weekly", got.Recurrence)

	assert.Equal(t, http.StatusOK, f.do(f.admin(), "PATCH", "/api/v1/payables/"+p.ID, `{}`).Code)
	for name, patch := range map[string]string{
		"descrição vazia":     `{"description":" "}`,
		"valor zero":          `{"amount_cents":0}`,
		"categoria inválida":  `{"category":"food"}`,
		"vencimento inválido": `{"due_date":"ontem"}`,
		"forma inválida":      `{"method":"cheque"}`,
	} {
		w := f.do(f.admin(), "PATCH", "/api/v1/payables/"+p.ID, patch)
		assert.Equal(t, http.StatusUnprocessableEntity, w.Code, name+": "+w.Body.String())
	}

	// Conta paga não muda nem é arquivada.
	f.pay(f.admin(), p.ID)
	assert.Equal(t, http.StatusConflict, f.do(f.admin(), "PATCH", "/api/v1/payables/"+p.ID, `{"description":"x"}`).Code)
	assert.Equal(t, http.StatusConflict, f.do(f.admin(), "DELETE", "/api/v1/payables/"+p.ID, "").Code)

	// Conta em aberto é arquivada e some de tudo.
	open := f.create(f.admin(), "Para arquivar", "other", 100, day(2))
	require.Equal(t, http.StatusNoContent, f.do(f.admin(), "DELETE", "/api/v1/payables/"+open.ID, "").Code)
	assert.Equal(t, http.StatusNotFound, f.do(f.admin(), "GET", "/api/v1/payables/"+open.ID, "").Code)
	assert.Equal(t, http.StatusNotFound, f.do(f.admin(), "DELETE", "/api/v1/payables/"+open.ID, "").Code)
	assert.Equal(t, http.StatusNotFound, f.do(f.admin(), "PATCH", "/api/v1/payables/"+open.ID, `{"description":"x"}`).Code)
	assert.Equal(t, http.StatusNotFound, f.do(f.admin(), "POST", "/api/v1/payables/"+open.ID+"/pay", "").Code)
	list, _ := f.list(f.admin(), "status=all&due=all")
	assert.NotContains(t, descriptions(list), "Para arquivar")
	// Só a próxima semanal gerada ao pagar a outra está a vencer; a arquivada não conta.
	s := decode[summary](t, f.do(f.admin(), "GET", "/api/v1/payables/summary?status=all&due=all", ""))
	assert.Equal(t, group{1, 250}, s.Groups.Upcoming)
}

func TestPayUnpayAndRecurrence(t *testing.T) {
	f := newFixture(t)
	admin := f.env.A.Admin

	// Sem repetição: paga e nada mais é criado.
	one := f.create(admin.Token, "Avulsa", "other", 5000, day(3))
	paid := f.pay(admin.Token, one.ID)
	assert.Equal(t, "paid", paid.Status)
	assert.Equal(t, today.Format("2006-01-02"), *paid.PaidAt)
	assert.Equal(t, admin.ID.String(), *paid.PaidBy)
	all, _ := f.list(admin.Token, "status=all&due=all")
	assert.Len(t, all, 1)
	assert.Equal(t, http.StatusConflict, f.do(admin.Token, "POST", "/api/v1/payables/"+one.ID+"/pay", "").Code, "pagar duas vezes")

	// Desfazer reabre; desfazer de novo é conflito.
	w := f.do(admin.Token, "POST", "/api/v1/payables/"+one.ID+"/unpay", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	reopened := decode[payable](t, w)
	assert.Nil(t, reopened.PaidAt)
	assert.Nil(t, reopened.PaidBy)
	assert.Equal(t, "upcoming", reopened.Status)
	assert.Equal(t, http.StatusConflict, f.do(admin.Token, "POST", "/api/v1/payables/"+one.ID+"/unpay", "").Code)

	// Mensal de 31/01: a próxima é 28/02, com os mesmos dados.
	m := f.create(admin.Token, "Aluguel", "rent", 350000, "2027-01-31", map[string]any{
		"supplier": "Imob", "method": "boleto", "recurrence": "monthly", "notes": "obs",
	})
	f.pay(admin.Token, m.ID)
	next := f.nextOf(m.ID)
	assert.Equal(t, "2027-02-28", next.DueDate)
	assert.Equal(t, "Aluguel", next.Description, "descrição copiada como está")
	assert.Equal(t, "Imob", *next.Supplier)
	assert.Equal(t, "rent", next.Category)
	assert.Equal(t, int64(350000), next.AmountCents)
	assert.Equal(t, "boleto", *next.Method)
	assert.Equal(t, "monthly", next.Recurrence)
	assert.Equal(t, "obs", *next.Notes)
	assert.Nil(t, next.PaidAt)
	assert.Nil(t, next.Attachment)
	assert.Equal(t, m.ID, *next.PreviousID)

	// Desfazer e pagar de novo não cria outra.
	require.Equal(t, http.StatusOK, f.do(admin.Token, "POST", "/api/v1/payables/"+m.ID+"/unpay", "").Code)
	f.pay(admin.Token, m.ID)
	assert.Equal(t, 1, f.countNextOf(m.ID))

	// Semanal e anual.
	wk := f.create(admin.Token, "Semanal", "other", 100, "2027-03-01", map[string]any{"recurrence": "weekly"})
	f.pay(admin.Token, wk.ID)
	assert.Equal(t, "2027-03-08", f.nextOf(wk.ID).DueDate)
	yr := f.create(admin.Token, "Anual", "taxes", 100, "2028-02-29", map[string]any{"recurrence": "yearly"})
	f.pay(admin.Token, yr.ID)
	assert.Equal(t, "2029-02-28", f.nextOf(yr.ID).DueDate)
}

func (f fixture) nextOf(prevID string) payable {
	f.t.Helper()
	var found []payable
	list, _ := f.list(f.env.A.Admin.Token, "status=open&due=all")
	for _, p := range list {
		if p.PreviousID != nil && *p.PreviousID == prevID {
			found = append(found, p)
		}
	}
	require.Len(f.t, found, 1, "uma conta seguinte")
	return found[0]
}

func (f fixture) countNextOf(prevID string) int {
	f.t.Helper()
	list, _ := f.list(f.env.A.Admin.Token, "status=all&due=all&page_size=100")
	n := 0
	for _, p := range list {
		if p.PreviousID != nil && *p.PreviousID == prevID {
			n++
		}
	}
	return n
}

// seed cria o cenário da lista; os valores (100, 200, 400...) são distintos
// para o resumo identificar cada conta.
func (f fixture) seed() map[string]payable {
	f.t.Helper()
	tok := f.admin()
	monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	items := map[string]payable{
		"overdue": f.create(tok, "Vencida de laboratório", "lab", 100, day(-3), map[string]any{"supplier": "Lab Sorriso"}),
		"today":   f.create(tok, "Vence hoje", "payroll", 200, day(0)),
		"soon":    f.create(tok, "Em três dias", "rent", 400, day(3)),
		"later":   f.create(tok, "Em vinte dias", "taxes", 800, day(20)),
		"far":     f.create(tok, "Em quarenta e cinco dias", "other", 1600, day(45)),
		"paid":    f.create(tok, "Paga no mês", "materials", 3200, monthStart),
		"oldpaid": f.create(tok, "Paga de outro mês", "materials", 6400, today.AddDate(0, -2, 0).Format("2006-01-02")),
	}
	f.pay(tok, items["paid"].ID)
	f.pay(tok, items["oldpaid"].ID)
	return items
}

func TestListFilters(t *testing.T) {
	f := newFixture(t)
	f.seed()
	monthEnd := time.Date(today.Year(), today.Month()+1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
	inMonth := func(offset int) bool { return !today.AddDate(0, 0, offset).After(monthEnd) }

	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"padrão: em aberto, próximos 30 dias",
			"", []string{"Vencida de laboratório", "Vence hoje", "Em três dias", "Em vinte dias"}},
		{"7 dias", "due=7d", []string{"Vencida de laboratório", "Vence hoje", "Em três dias"}},
		{"30 dias explícito", "due=30d", []string{"Vencida de laboratório", "Vence hoje", "Em três dias", "Em vinte dias"}},
		{"tudo", "due=all", []string{"Vencida de laboratório", "Vence hoje", "Em três dias", "Em vinte dias", "Em quarenta e cinco dias"}},
		{"só vencidas", "status=overdue", []string{"Vencida de laboratório"}},
		{"vencidas ignoram o filtro de vencimento", "status=overdue&due=7d", []string{"Vencida de laboratório"}},
		{"pagas com vencimento no mês", "status=paid", []string{"Paga no mês"}},
		{"todas", "status=all&due=all", []string{
			"Vencida de laboratório", "Vence hoje", "Em três dias", "Em vinte dias", "Em quarenta e cinco dias", "Paga no mês"}},
		{"todas em 7 dias: pagas não são cortadas", "status=all&due=7d", []string{
			"Vencida de laboratório", "Vence hoje", "Em três dias", "Paga no mês"}},
		{"categoria", "category=rent&due=all", []string{"Em três dias"}},
		{"busca na descrição", "q=vinte&due=all", []string{"Em vinte dias"}},
		{"busca sem caixa", "q=VENCE%20HOJE", []string{"Vence hoje"}},
		{"busca no fornecedor", "q=sorriso&due=all", []string{"Vencida de laboratório"}},
		{"busca sem resultado", "q=inexistente&due=all", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, total := f.list(f.admin(), tt.query)
			assert.Equal(t, tt.want, descriptions(list))
			assert.Equal(t, int64(len(tt.want)), total)
		})
	}

	t.Run("este mês", func(t *testing.T) {
		want := []string{"Vencida de laboratório", "Vence hoje"}
		for _, c := range []struct {
			offset int
			name   string
		}{{3, "Em três dias"}, {20, "Em vinte dias"}, {45, "Em quarenta e cinco dias"}} {
			if inMonth(c.offset) {
				want = append(want, c.name)
			}
		}
		list, _ := f.list(f.admin(), "due=month")
		assert.Equal(t, want, descriptions(list))
	})

	t.Run("ordem: vencidas, hoje, próximas e pagas por último", func(t *testing.T) {
		list, _ := f.list(f.admin(), "status=all&due=all")
		var statuses []string
		for _, p := range list {
			statuses = append(statuses, p.Status)
		}
		assert.Equal(t, []string{"overdue", "due_today", "upcoming", "upcoming", "upcoming", "paid"}, statuses)
	})

	t.Run("situação e dias", func(t *testing.T) {
		list, _ := f.list(f.admin(), "due=7d")
		assert.Equal(t, "overdue", list[0].Status)
		assert.Equal(t, 3, list[0].Days)
		assert.Equal(t, "due_today", list[1].Status)
		assert.Equal(t, 0, list[1].Days)
		assert.Equal(t, "upcoming", list[2].Status)
		assert.Equal(t, 3, list[2].Days)
	})

	t.Run("paginação", func(t *testing.T) {
		list, total := f.list(f.admin(), "status=all&due=all&page_size=2&page=2")
		assert.Equal(t, int64(6), total, "total é do conjunto inteiro")
		assert.Equal(t, []string{"Em três dias", "Em vinte dias"}, descriptions(list))
	})

	t.Run("filtro inválido", func(t *testing.T) {
		for _, q := range []string{"status=late", "due=90d", "category=food"} {
			assert.Equal(t, http.StatusUnprocessableEntity, f.do(f.admin(), "GET", "/api/v1/payables?"+q, "").Code, q)
			assert.Equal(t, http.StatusUnprocessableEntity, f.do(f.admin(), "GET", "/api/v1/payables/summary?"+q, "").Code, q)
			assert.Equal(t, http.StatusUnprocessableEntity, f.do(f.admin(), "GET", "/api/v1/payables/export?"+q, "").Code, q)
		}
	})
}

func TestSummary(t *testing.T) {
	f := newFixture(t)
	f.seed()
	monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, 0)
	inMonth := func(d time.Time) bool { return !d.Before(monthStart) && d.Before(monthEnd) }

	// Valor e vencimento de cada conta em aberto ou paga do mês.
	type item struct {
		cents    int64
		due      time.Time
		category string
	}
	var month []item
	for _, it := range []item{
		{100, today.AddDate(0, 0, -3), "lab"}, {200, today, "payroll"}, {400, today.AddDate(0, 0, 3), "rent"},
		{800, today.AddDate(0, 0, 20), "taxes"}, {1600, today.AddDate(0, 0, 45), "other"},
		{3200, monthStart, "materials"}, {6400, today.AddDate(0, -2, 0), "materials"},
	} {
		if inMonth(it.due) {
			month = append(month, it)
		}
	}
	var planned int64
	byCat := map[string]int64{}
	for _, it := range month {
		planned += it.cents
		byCat[it.category] += it.cents
	}

	get := func(query string) summary {
		w := f.do(f.admin(), "GET", "/api/v1/payables/summary?"+query, "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		return decode[summary](t, w)
	}
	s := get("")
	assert.Equal(t, int64(1), s.OverdueCount)
	assert.Equal(t, int64(100), s.OverdueCents)
	assert.Equal(t, int64(200), s.DueTodayCents)
	assert.Equal(t, int64(400), s.Next7DaysCents, "de amanhã até hoje + 7")
	assert.Equal(t, int64(3200), s.PaidMonthCents, "só a paga com vencimento no mês")
	assert.Equal(t, planned, s.PlannedMonthCents)

	// Padrão (em aberto, 30 dias): o grupo "pagas" fica vazio.
	assert.Equal(t, group{1, 100}, s.Groups.Overdue)
	assert.Equal(t, group{1, 200}, s.Groups.DueToday)
	assert.Equal(t, group{2, 1200}, s.Groups.Upcoming)
	assert.Equal(t, group{}, s.Groups.Paid)

	// Os filtros mudam os grupos, não os indicadores.
	all := get("status=all&due=all")
	assert.Equal(t, group{3, 2800}, all.Groups.Upcoming)
	assert.Equal(t, group{1, 3200}, all.Groups.Paid)
	only := get("status=overdue")
	assert.Equal(t, group{1, 100}, only.Groups.Overdue)
	assert.Equal(t, group{}, only.Groups.Upcoming)
	assert.Equal(t, group{}, get("category=rent&due=7d").Groups.Overdue)
	for _, other := range []summary{all, only, get("q=laboratório"), get("category=rent")} {
		assert.Equal(t, s.OverdueCount, other.OverdueCount)
		assert.Equal(t, s.OverdueCents, other.OverdueCents)
		assert.Equal(t, s.DueTodayCents, other.DueTodayCents)
		assert.Equal(t, s.Next7DaysCents, other.Next7DaysCents)
		assert.Equal(t, s.PaidMonthCents, other.PaidMonthCents)
		assert.Equal(t, s.PlannedMonthCents, other.PlannedMonthCents)
		assert.Equal(t, s.ByCategory, other.ByCategory)
	}

	// Por categoria: da maior para a menor, e a soma é o previsto do mês.
	var sum, prev int64 = 0, 1 << 62
	for _, c := range s.ByCategory {
		assert.Equal(t, byCat[c.Category], c.TotalCents, c.Category)
		assert.LessOrEqual(t, c.TotalCents, prev)
		prev = c.TotalCents
		sum += c.TotalCents
	}
	assert.Equal(t, planned, sum)
	assert.Len(t, s.ByCategory, len(byCat))
}

func readCSV(t *testing.T, w *httptest.ResponseRecorder) [][]string {
	t.Helper()
	require.Equal(t, "text/csv; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Contains(t, w.Header().Get("Content-Disposition"), "attachment; filename=\"contas-a-pagar-")
	raw := w.Body.Bytes()
	require.True(t, bytes.HasPrefix(raw, []byte("\xEF\xBB\xBF")), "BOM UTF-8")
	r := csv.NewReader(bytes.NewReader(raw[3:]))
	r.Comma = ';'
	rows, err := r.ReadAll()
	require.NoError(t, err)
	return rows
}

func TestExport(t *testing.T) {
	f := newFixture(t)
	f.create(f.admin(), "=HYPERLINK(\"x\")", "lab", 123456, day(-2), map[string]any{
		"supplier": "Lab; Sorriso", "method": "pix", "notes": "linha 1\nlinha 2",
	})
	paid := f.create(f.admin(), "Luz", "utilities", 18990, day(0))
	f.pay(f.admin(), paid.ID)
	f.create(f.admin(), "Longe", "other", 100, day(60))

	w := f.do(f.admin(), "GET", "/api/v1/payables/export?status=all", "")
	require.Equal(t, http.StatusOK, w.Code)
	rows := readCSV(t, w)
	require.Len(t, rows, 3, "o filtro vale e a exportação não pagina: vencida e paga, sem a de 60 dias")
	assert.Equal(t, []string{"Descrição", "Fornecedor", "Categoria", "Vencimento", "Valor (R$)", "Forma", "Situação", "Pago em", "Observações"}, rows[0])
	dmy := func(offset int) string { return today.AddDate(0, 0, offset).Format("02/01/2006") }
	assert.Equal(t, []string{"'=HYPERLINK(\"x\")", "Lab; Sorriso", "Laboratório", dmy(-2), "1234,56", "PIX", "Vencida há 2 dias", "", "linha 1\nlinha 2"}, rows[1])
	assert.Equal(t, []string{"Luz", "", "Contas de consumo", dmy(0), "189,90", "", "Paga", dmy(0), ""}, rows[2])

	// Mesmos filtros da lista: só vencidas, e com a busca.
	assert.Len(t, readCSV(t, f.do(f.admin(), "GET", "/api/v1/payables/export?status=overdue", "")), 2)
	assert.Len(t, readCSV(t, f.do(f.admin(), "GET", "/api/v1/payables/export?status=all&q=luz", "")), 2)
	assert.Len(t, readCSV(t, f.do(f.admin(), "GET", "/api/v1/payables/export?status=all&due=all", "")), 4)
}

// put envia o arquivo direto à URL assinada, como o navegador faria.
func put(t *testing.T, rawURL, contentType string, data []byte) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, rawURL, bytes.NewReader(data))
	require.NoError(t, err)
	req.Header.Set("Content-Type", contentType)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

func get(t *testing.T, rawURL string) (int, http.Header, []byte) {
	t.Helper()
	resp, err := http.Get(rawURL)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, resp.Header, b
}

type upload struct {
	UploadURL string `json:"upload_url"`
	ExpiresAt string `json:"expires_at"`
}

type download struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func (f fixture) requestAttachment(id, name, contentType string, size int) *httptest.ResponseRecorder {
	return f.do(f.admin(), "POST", "/api/v1/payables/"+id+"/attachment",
		fmt.Sprintf(`{"name":%q,"content_type":%q,"size_bytes":%d}`, name, contentType, size))
}

func TestAttachment(t *testing.T) {
	f := newFixture(t)
	p := f.create(f.admin(), "Boleto do laboratório", "lab", 5000, day(4))
	path := "/api/v1/payables/" + p.ID + "/attachment"

	// Sem anexo.
	assert.Equal(t, http.StatusNotFound, f.do(f.admin(), "GET", path, "").Code)
	assert.Equal(t, http.StatusNotFound, f.do(f.admin(), "POST", path+"/confirm", "").Code)

	// Validação do que o cliente declara.
	assert.Equal(t, http.StatusUnprocessableEntity, f.requestAttachment(p.ID, "a.txt", "text/plain", 10).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, f.requestAttachment(p.ID, "a.pdf", "application/pdf", 0).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, f.requestAttachment(p.ID, "a.pdf", "application/pdf", 16<<20).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, f.requestAttachment(p.ID, "  ", "application/pdf", 10).Code)

	// Confirmar antes de enviar o arquivo.
	w := f.requestAttachment(p.ID, "../boleto.pdf", "application/pdf", len(pdfBytes))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	up := decode[upload](t, w)
	assert.NotEmpty(t, up.ExpiresAt)
	assert.Equal(t, http.StatusConflict, f.do(f.admin(), "POST", path+"/confirm", "").Code)
	// Pendente: a conta ainda não mostra anexo, e não há o que baixar.
	assert.Nil(t, decode[payable](t, f.do(f.admin(), "GET", "/api/v1/payables/"+p.ID, "")).Attachment)
	assert.Equal(t, http.StatusNotFound, f.do(f.admin(), "GET", path, "").Code)

	// Fluxo completo.
	require.Equal(t, http.StatusOK, put(t, up.UploadURL, "application/pdf", pdfBytes))
	w = f.do(f.admin(), "POST", path+"/confirm", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	confirmed := decode[payable](t, w)
	require.NotNil(t, confirmed.Attachment)
	assert.Equal(t, "boleto.pdf", confirmed.Attachment.Name, "sem diretório")
	assert.Equal(t, "application/pdf", confirmed.Attachment.ContentType)
	assert.Equal(t, int64(len(pdfBytes)), confirmed.Attachment.SizeBytes)
	assert.Equal(t, http.StatusOK, f.do(f.admin(), "POST", path+"/confirm", "").Code, "confirmar de novo")

	dl := decode[download](t, f.do(f.admin(), "GET", path, ""))
	assert.Equal(t, "boleto.pdf", dl.Name)
	status, header, got := get(t, dl.URL)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, pdfBytes, got)
	assert.Contains(t, header.Get("Content-Disposition"), "attachment")
	_, header, _ = get(t, decode[download](t, f.do(f.admin(), "GET", path+"?disposition=inline", "")).URL)
	assert.Contains(t, header.Get("Content-Disposition"), "inline")
	assert.Equal(t, http.StatusUnprocessableEntity, f.do(f.admin(), "GET", path+"?disposition=x", "").Code)
	u, err := url.Parse(dl.URL)
	require.NoError(t, err)
	assert.NotContains(t, u.Path, "boleto", "a chave não leva o nome do arquivo")

	// Anexar em conta paga também vale; a conta paga não muda de situação.
	f.pay(f.admin(), p.ID)
	assert.Equal(t, http.StatusCreated, f.requestAttachment(p.ID, "comprovante.pdf", "application/pdf", len(pdfBytes)).Code)
}

func TestAttachmentInvalidContent(t *testing.T) {
	f := newFixture(t)
	p := f.create(f.admin(), "Conta", "other", 100, day(1))
	path := "/api/v1/payables/" + p.ID + "/attachment"

	// Declara PDF e envia texto do mesmo tamanho: 422, e o registro é limpo.
	fake := bytes.Repeat([]byte("z"), 50)
	up := decode[upload](t, f.requestAttachment(p.ID, "falso.pdf", "application/pdf", len(fake)))
	require.Equal(t, http.StatusOK, put(t, up.UploadURL, "application/pdf", fake))
	assert.Equal(t, http.StatusUnprocessableEntity, f.do(f.admin(), "POST", path+"/confirm", "").Code)
	assert.Equal(t, http.StatusNotFound, f.do(f.admin(), "POST", path+"/confirm", "").Code, "o anexo inválido foi descartado")
	assert.Nil(t, decode[payable](t, f.do(f.admin(), "GET", "/api/v1/payables/"+p.ID, "")).Attachment)

	// Imagem PNG válida passa.
	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}, bytes.Repeat([]byte{0}, 40)...)
	up = decode[upload](t, f.requestAttachment(p.ID, "foto.png", "image/png", len(png)))
	require.Equal(t, http.StatusOK, put(t, up.UploadURL, "image/png", png))
	w := f.do(f.admin(), "POST", path+"/confirm", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "image/png", decode[payable](t, w).Attachment.ContentType)

	// Um anexo novo substitui o anterior.
	up = decode[upload](t, f.requestAttachment(p.ID, "novo.pdf", "application/pdf", len(pdfBytes)))
	require.Equal(t, http.StatusOK, put(t, up.UploadURL, "application/pdf", pdfBytes))
	w = f.do(f.admin(), "POST", path+"/confirm", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "novo.pdf", decode[payable](t, w).Attachment.Name)
}
