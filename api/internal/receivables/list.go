package receivables

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// Kind é a origem de uma conta a receber.
type Kind string

const (
	KindInstallment  Kind = "installment"   // parcela de orçamento aceito
	KindQuoteBalance Kind = "quote_balance" // saldo de orçamento aceito sem parcelas
	KindVisitCharge  Kind = "visit_charge"  // cobrança de visita
)

// Filtro de situação da lista (?status=).
const (
	FilterOpen    = "open"
	FilterOverdue = "overdue"
	FilterPaid    = "paid"
	FilterAll     = "all"
)

// Filtro de vencimento da lista (?due=): limita as contas a vencer.
const (
	Due7Days  = "7d"
	Due30Days = "30d"
	DueMonth  = "month"
	DueAll    = "all"
)

// Origin diz de onde vem a conta; o frontend monta o texto. Os campos que
// não se aplicam à origem ficam nulos.
type Origin struct {
	QuoteNumber       *int32
	InstallmentNumber *int32
	InstallmentCount  *int32
	PlanNumber        *int32
	ProcedureName     *string
}

// Row é uma linha da lista de contas a receber. AmountCents é o valor da
// conta; OpenCents, o que falta receber. Days é o atraso ou o prazo em dias.
type Row struct {
	Kind          Kind
	QuoteID       *uuid.UUID
	VisitChargeID *uuid.UUID
	PatientID     uuid.UUID
	PatientName   string
	Origin        Origin
	DueDate       time.Time
	// PaidOn é o dia do pagamento que quitou a conta (data sem hora, UTC
	// 00:00); zero enquanto há valor em aberto. É ele que põe a conta quitada
	// em "Recebidas" de um mês, não o vencimento.
	PaidOn time.Time
	// Method é a forma prevista na conta em aberto (parcela) e a do último
	// pagamento na quitada; nil quando não há. Installments é o parcelamento
	// do crédito do último pagamento.
	Method       *payments.Method
	Installments *int32
	AmountCents  br.Cents
	OpenCents    br.Cents
	Status       Status
	Days         int

	id uuid.UUID // desempate estável na ordenação
}

// Value é o valor que a lista mostra: o que falta receber e, na conta
// quitada, o valor total.
func (r Row) Value() br.Cents {
	if r.Status == StatusPaid {
		return r.AmountCents
	}
	return r.OpenCents
}

// LastPayment é o último pagamento do orçamento ou da cobrança.
type LastPayment struct {
	Method       payments.Method
	Installments *int32
}

// lastPayment devolve nil quando não há pagamento (method vazio).
func lastPayment(method string, installments *int32) *LastPayment {
	if method == "" {
		return nil
	}
	return &LastPayment{Method: payments.Method(method), Installments: installments}
}

// Entry é um lançamento do livro payments de um orçamento ou de uma cobrança:
// o pagamento (Cents positivo) ou o estorno (negativo), no dia PaidAt (data
// sem hora, UTC 00:00).
type Entry struct {
	PaidAt time.Time
	Cents  br.Cents
}

// settledOn devolve o dia em que o líquido pago passou a cobrir threshold e
// não deixou mais de cobrir até o fim do livro, que vem na ordem em que os
// lançamentos aconteceram. false quando o líquido não cobre threshold. Um
// estorno que reabre a conta apaga a data; o pagamento seguinte que a quita
// de novo a refaz.
func settledOn(ledger []Entry, threshold br.Cents) (time.Time, bool) {
	if threshold <= 0 {
		return time.Time{}, false
	}
	var net br.Cents
	var at time.Time
	var settled bool
	for _, e := range ledger {
		net += e.Cents
		switch {
		case net < threshold:
			settled = false
		case !settled:
			at, settled = e.PaidAt, true
		}
	}
	if !settled {
		return time.Time{}, false
	}
	return at, true
}

// paidDay é o dia que a conta quitada foi paga: o do lançamento que cobriu
// threshold (o valor acumulado até ela). Sem lançamento que a cubra, como a
// cobrança de valor zero, vale o vencimento.
func paidDay(ledger []Entry, threshold br.Cents, due time.Time) time.Time {
	if at, ok := settledOn(ledger, threshold); ok {
		return at
	}
	return due
}

// QuoteSource é um orçamento aceito com o que se lê dele e do livro. Sem
// Installments, vira uma linha de saldo com vencimento em AcceptedOn. Ledger
// são os pagamentos e estornos do orçamento, em ordem.
type QuoteSource struct {
	QuoteID      uuid.UUID
	PatientID    uuid.UUID
	PatientName  string
	Number       int32
	TotalCents   br.Cents
	NetPaidCents br.Cents // pagamentos menos estornos
	AcceptedOn   time.Time
	Last         *LastPayment
	Ledger       []Entry
	Installments []Installment
}

// ChargeSource é uma cobrança de visita. AmountCents já tem o desconto.
type ChargeSource struct {
	ID            uuid.UUID
	PatientID     uuid.UUID
	PatientName   string
	PlanNumber    *int32
	ProcedureName string
	ChargeDate    time.Time
	AmountCents   br.Cents
	NetPaidCents  br.Cents
	Last          *LastPayment
	Ledger        []Entry
}

// buildRows monta as linhas das três origens, com a situação em relação a
// now (dia local da clínica).
func buildRows(quotes []QuoteSource, charges []ChargeSource, now time.Time) []Row {
	var rows []Row
	for _, q := range quotes {
		rows = append(rows, quoteRows(q, now)...)
	}
	for _, c := range charges {
		rows = append(rows, chargeRow(c, now))
	}
	return rows
}

func quoteRows(q QuoteSource, now time.Time) []Row {
	base := Row{QuoteID: &q.QuoteID, PatientID: q.PatientID, PatientName: q.PatientName}
	if len(q.Installments) == 0 {
		open := max(q.TotalCents-q.NetPaidCents, 0)
		row := base
		row.Kind, row.id = KindQuoteBalance, q.QuoteID
		row.Origin = Origin{QuoteNumber: &q.Number}
		row.DueDate, row.AmountCents, row.OpenCents = q.AcceptedOn, q.TotalCents, open
		row.Status, row.Days = classify(q.AcceptedOn, dateOf(now), open)
		if row.Status == StatusPaid {
			row.PaidOn = paidDay(q.Ledger, q.TotalCents, q.AcceptedOn)
		}
		return []Row{withMethod(row, nil, q.Last)}
	}
	views := view(q.Installments, q.NetPaidCents, now)
	count := int32(len(views))
	rows := make([]Row, len(views))
	var upTo br.Cents // valor acumulado até a parcela: o que o líquido pago precisa cobrir
	for i, v := range views {
		upTo += v.AmountCents
		row := base
		row.Kind, row.id = KindInstallment, v.ID
		row.Origin = Origin{QuoteNumber: &q.Number, InstallmentNumber: &views[i].Number, InstallmentCount: &count}
		row.DueDate, row.AmountCents, row.OpenCents = v.DueDate, v.AmountCents, v.OpenCents
		row.Status, row.Days = v.Status, v.Days
		if row.Status == StatusPaid {
			row.PaidOn = paidDay(q.Ledger, upTo, v.DueDate)
		}
		rows[i] = withMethod(row, v.Method, q.Last)
	}
	return rows
}

func chargeRow(c ChargeSource, now time.Time) Row {
	open := max(c.AmountCents-c.NetPaidCents, 0)
	row := Row{
		Kind: KindVisitCharge, VisitChargeID: &c.ID, PatientID: c.PatientID, PatientName: c.PatientName,
		Origin:  Origin{PlanNumber: c.PlanNumber, ProcedureName: &c.ProcedureName},
		DueDate: c.ChargeDate, AmountCents: c.AmountCents, OpenCents: open, id: c.ID,
	}
	row.Status, row.Days = classify(c.ChargeDate, dateOf(now), open)
	if row.Status == StatusPaid {
		row.PaidOn = paidDay(c.Ledger, c.AmountCents, c.ChargeDate)
	}
	return withMethod(row, nil, c.Last)
}

// withMethod define a forma da linha: a do último pagamento na conta
// quitada, senão a prevista (nil se não há). O parcelamento só existe no
// crédito.
func withMethod(r Row, planned *payments.Method, last *LastPayment) Row {
	if r.Status != StatusPaid || last == nil {
		r.Method = planned
		return r
	}
	m := last.Method
	r.Method = &m
	if m == payments.MethodCreditCard {
		r.Installments = last.Installments
	}
	return r
}

// Filter é o filtro da lista, da exportação e dos totais por grupo.
type Filter struct {
	Status    string
	Due       string
	DentistID *uuid.UUID
	Q         string
}

// newFilter aplica os padrões (em aberto, próximos 30 dias) e confere os
// valores. dentistID vazio não filtra.
func newFilter(status, due, dentistID, q string) (Filter, error) {
	f := Filter{Status: status, Due: due, Q: strings.TrimSpace(q)}
	if f.Status == "" {
		f.Status = FilterOpen
	}
	if f.Due == "" {
		f.Due = Due30Days
	}
	fields := map[string]string{}
	if !slices.Contains([]string{FilterOpen, FilterOverdue, FilterPaid, FilterAll}, f.Status) {
		fields["status"] = "Situação inválida"
	}
	if !slices.Contains([]string{Due7Days, Due30Days, DueMonth, DueAll}, f.Due) {
		fields["due"] = "Vencimento inválido"
	}
	if dentistID != "" {
		id, err := uuid.Parse(dentistID)
		if err != nil {
			fields["dentist_id"] = "Dentista inválido"
		}
		f.DentistID = &id
	}
	if len(fields) > 0 {
		return Filter{}, httpx.ValidationError(fields)
	}
	return f, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// search transforma a busca nos filtros das queries: o padrão LIKE do nome do
// paciente ("maria silva" vira "%maria%silva%") e o número do orçamento, se
// a busca for um número (com ou sem "#"). Busca vazia não filtra.
func (f Filter) search() (namePattern string, quoteNumber *int32) {
	if f.Q == "" {
		return "", nil
	}
	words := strings.Fields(f.Q)
	for i, w := range words {
		words[i] = likeEscaper.Replace(w)
	}
	namePattern = "%" + strings.Join(words, "%") + "%"
	if n, err := strconv.ParseInt(strings.TrimPrefix(f.Q, "#"), 10, 32); err == nil && n > 0 {
		num := int32(n)
		quoteNumber = &num
	}
	return namePattern, quoteNumber
}

// monthBounds devolve o primeiro dia do mês de today e o do mês seguinte.
func monthBounds(today time.Time) (start, end time.Time) {
	y, m, _ := today.Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC), time.Date(y, m+1, 1, 0, 0, 0, 0, time.UTC)
}

func inMonth(d, start, end time.Time) bool { return !d.Before(start) && d.Before(end) }

// dueLimit é o último vencimento que ?due= deixa passar entre as contas a
// vencer; nil não limita.
func dueLimit(due string, today time.Time) *time.Time {
	var limit time.Time
	switch due {
	case Due7Days:
		limit = today.AddDate(0, 0, 7)
	case Due30Days:
		limit = today.AddDate(0, 0, 30)
	case DueMonth:
		_, end := monthBounds(today)
		limit = end.AddDate(0, 0, -1)
	default:
		return nil
	}
	return &limit
}

// matches diz se a linha entra no filtro: em aberto mostra vencidas, hoje e
// a vencer (estas limitadas por ?due=); vencidas, só as vencidas; quitadas,
// as pagas no mês corrente, qualquer que seja o vencimento; todas, os quatro
// grupos. As vencidas ignoram ?due=.
func (f Filter) matches(r Row, today time.Time) bool {
	switch r.Status {
	case StatusOverdue:
		return f.Status != FilterPaid
	case StatusPaid:
		start, end := monthBounds(today)
		return (f.Status == FilterPaid || f.Status == FilterAll) && inMonth(r.PaidOn, start, end)
	}
	if f.Status != FilterOpen && f.Status != FilterAll {
		return false
	}
	limit := dueLimit(f.Due, today)
	return limit == nil || !r.DueDate.After(*limit)
}

// groupRank é a ordem dos grupos na lista: vencidas, hoje, a vencer, quitadas.
func groupRank(s Status) int {
	switch s {
	case StatusOverdue:
		return 0
	case StatusDueToday:
		return 1
	case StatusUpcoming:
		return 2
	}
	return 3
}

// compareRows é a ordem total da lista e da exportação: grupo (vencidas, hoje,
// a vencer, quitadas), vencimento (o mais antigo primeiro; nas quitadas, o dia
// do pagamento e depois o vencimento, o mais recente primeiro), nome do paciente, número do orçamento, número da parcela e,
// por fim, o id da origem. Linha sem orçamento (cobrança de visita) vem depois
// das de orçamento, e linha sem parcela, antes das parcelas. Como o id fecha o
// desempate, a ordem não depende da que o banco devolveu, e as páginas não
// repetem nem perdem linhas.
func compareRows(a, b Row) int {
	date := a.DueDate.Compare(b.DueDate)
	if a.Status == StatusPaid {
		date = -cmp.Or(a.PaidOn.Compare(b.PaidOn), date)
	}
	return cmp.Or(
		cmp.Compare(groupRank(a.Status), groupRank(b.Status)),
		date,
		cmp.Compare(a.PatientName, b.PatientName),
		compareNumber(a.Origin.QuoteNumber, b.Origin.QuoteNumber, true),
		compareNumber(a.Origin.InstallmentNumber, b.Origin.InstallmentNumber, false),
		strings.Compare(a.id.String(), b.id.String()),
	)
}

// compareNumber compara dois números opcionais; o nil vai para o fim se
// nilLast, senão para o começo.
func compareNumber(a, b *int32, nilLast bool) int {
	if a != nil && b != nil {
		return cmp.Compare(*a, *b)
	}
	if (a == nil) == (b == nil) {
		return 0
	}
	// só um é nil: vai depois do outro se nilLast, antes se não
	if (a == nil) == nilLast {
		return 1
	}
	return -1
}

// selectRows devolve as linhas do filtro na ordem de compareRows. Não altera
// rows.
func selectRows(rows []Row, f Filter, now time.Time) []Row {
	today := dateOf(now)
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		if f.matches(r, today) {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, compareRows)
	return out
}

// pageOf devolve a fatia da página; página além do fim é vazia.
func pageOf(rows []Row, p httpx.Pagination) []Row {
	start := min(int(p.Offset()), len(rows))
	end := min(start+int(p.Limit()), len(rows))
	return rows[start:end]
}

// GroupTotal é a quantidade e a soma de um grupo da lista.
type GroupTotal struct {
	Count      int64
	TotalCents br.Cents
}

// Groups são os grupos da lista do conjunto filtrado inteiro.
type Groups struct {
	Overdue, DueToday, Upcoming, Paid GroupTotal
}

// groupTotals soma cada grupo pelo valor da linha (Row.Value).
func groupTotals(rows []Row) Groups {
	var g Groups
	for _, r := range rows {
		var t *GroupTotal
		switch r.Status {
		case StatusOverdue:
			t = &g.Overdue
		case StatusDueToday:
			t = &g.DueToday
		case StatusUpcoming:
			t = &g.Upcoming
		default:
			t = &g.Paid
		}
		t.Count++
		t.TotalCents += r.Value()
	}
	return g
}

// Indicators são os indicadores do painel; não mudam com os filtros.
type Indicators struct {
	// OverdueCount é o selo da aba: quantidade de contas vencidas.
	OverdueCount  int64
	OverdueCents  br.Cents // em aberto com vencimento antes de hoje
	DueTodayCount int64
	DueTodayCents br.Cents
	NextWeekCount int64
	NextWeekCents br.Cents // de amanhã até hoje + 7
	// Pacientes distintos de cada indicador: quem deve mais de uma conta
	// do grupo conta uma vez.
	OverduePatients    int64
	DueTodayPatients   int64
	NextWeekPatients   int64
	ReceivedMonthCents br.Cents // pago no mês (pelo dia do pagamento) menos estornos, de qualquer vencimento
	PlannedMonthCents  br.Cents // valor de todas as contas com vencimento no mês
	ReceivedPercent    int      // recebido sobre previsto, arredondado; passa de 100 se entrou conta atrasada
}

// indicators calcula os indicadores sobre todas as linhas (sem filtro).
// receivedMonth é o líquido do livro no mês (ReceivedInMonth): não sai das
// linhas, porque o pagamento parcial e o de conta de outro mês também contam.
func indicators(rows []Row, receivedMonth br.Cents, now time.Time) Indicators {
	start, end := monthBounds(dateOf(now))
	ind := Indicators{ReceivedMonthCents: receivedMonth}
	overdue, dueToday, nextWeek := patientSet{}, patientSet{}, patientSet{}
	for _, r := range rows {
		switch {
		case r.Status == StatusOverdue:
			ind.OverdueCount++
			ind.OverdueCents += r.OpenCents
			overdue.add(r.PatientID)
		case r.Status == StatusDueToday:
			ind.DueTodayCount++
			ind.DueTodayCents += r.OpenCents
			dueToday.add(r.PatientID)
		case r.Status == StatusUpcoming && r.Days <= 7:
			ind.NextWeekCount++
			ind.NextWeekCents += r.OpenCents
			nextWeek.add(r.PatientID)
		}
		if inMonth(r.DueDate, start, end) {
			ind.PlannedMonthCents += r.AmountCents
		}
	}
	ind.OverduePatients, ind.DueTodayPatients, ind.NextWeekPatients = overdue.len(), dueToday.len(), nextWeek.len()
	ind.ReceivedPercent = max(percentOf(ind.ReceivedMonthCents, ind.PlannedMonthCents), 0)
	return ind
}

// patientSet conta pacientes distintos.
type patientSet map[uuid.UUID]struct{}

func (s patientSet) add(id uuid.UUID) { s[id] = struct{}{} }
func (s patientSet) len() int64       { return int64(len(s)) }

// percentOf é part sobre whole em porcentagem inteira, arredondada; 0 se
// whole não é positivo.
func percentOf(part, whole br.Cents) int {
	if whole <= 0 {
		return 0
	}
	return int((part*100 + whole/2) / whole)
}

// Band é uma faixa de atraso.
type Band string

const (
	Band1to30  Band = "1_30"
	Band31to60 Band = "31_60"
	Band61to90 Band = "61_90"
	BandOver90 Band = "over_90"
)

var bands = []Band{Band1to30, Band31to60, Band61to90, BandOver90}

// bandOf devolve a faixa de uma conta vencida há days dias.
func bandOf(days int) Band {
	switch {
	case days <= 30:
		return Band1to30
	case days <= 60:
		return Band31to60
	case days <= 90:
		return Band61to90
	}
	return BandOver90
}

// AgeBucket é a quantidade e o valor em aberto das contas de uma faixa.
type AgeBucket struct {
	Band       Band
	Count      int64
	TotalCents br.Cents
}

// aging soma as contas vencidas por faixa de atraso; devolve sempre as
// quatro faixas, em ordem.
func aging(rows []Row) []AgeBucket {
	out := make([]AgeBucket, len(bands))
	for i, b := range bands {
		out[i].Band = b
	}
	for _, r := range rows {
		if r.Status != StatusOverdue {
			continue
		}
		i := slices.Index(bands, bandOf(r.Days))
		out[i].Count++
		out[i].TotalCents += r.OpenCents
	}
	return out
}
