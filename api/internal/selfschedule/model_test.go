package selfschedule

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinichours"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func patient(name string, social ...string) patients.Patient {
	p := patients.Patient{ID: uuid.New(), Data: patients.Data{FullName: name}}
	if len(social) > 0 {
		p.SocialName = &social[0]
	}
	return p
}

func TestIdentify(t *testing.T) {
	t.Parallel()
	ana, anaS := patient("Ana Souza"), patient("Ana Souza")
	bia := patient("Beatriz de Lima Santos", "Bia Santos")
	joao := patient("João da Silva")

	tests := []struct {
		name   string
		cands  []patients.Patient
		hint   string
		want   Outcome
		reason HandoffReason
		who    *patients.Patient
	}{
		{"sem ficha", nil, "", Handoff, ReasonUnknownPhone, nil},
		{"sem ficha com nome", nil, "Ana Souza", Handoff, ReasonUnknownPhone, nil},
		{"uma ficha dispensa o nome", []patients.Patient{ana}, "", Identified, "", &ana},
		{"uma ficha ignora nome diferente", []patients.Patient{ana}, "Maria Pereira", Identified, "", &ana},
		{"várias fichas sem nome pedem o nome", []patients.Patient{ana, joao}, "", NeedName, "", nil},
		{"várias fichas com só um nome pedem de novo", []patients.Patient{ana, joao}, "Ana", NeedName, "", nil},
		{"várias fichas, nome vazio de letras", []patients.Patient{ana, joao}, " 123 ", NeedName, "", nil},
		{"nome e sobrenome identificam", []patients.Patient{ana, joao}, "João Silva", Identified, "", &joao},
		{"ignora maiúsculas e acento", []patients.Patient{ana, joao}, "JOAO DA SILVA", Identified, "", &joao},
		{"nome do meio e partículas não contam", []patients.Patient{ana, bia}, "Beatriz Santos", Identified, "", &bia},
		{"nome social identifica", []patients.Patient{ana, bia}, "Bia Santos", Identified, "", &bia},
		{"pontuação separa palavras", []patients.Patient{ana, joao}, "Silva, João", Handoff, ReasonNameMismatch, nil},
		{"nome que não casa vai à recepção", []patients.Patient{ana, joao}, "Carlos Pereira", Handoff, ReasonNameMismatch, nil},
		{"só o primeiro nome casa: recepção", []patients.Patient{ana, joao}, "Ana Pereira", Handoff, ReasonNameMismatch, nil},
		{"só o sobrenome casa: recepção", []patients.Patient{ana, joao}, "Maria Souza", Handoff, ReasonNameMismatch, nil},
		{"nome social sem letras não quebra nem casa", []patients.Patient{patient("Zeca Prado", "123"), joao}, "João Silva", Identified, "", &joao},
		{"homônimos no mesmo telefone: recepção", []patients.Patient{ana, anaS}, "Ana Souza", Handoff, ReasonAmbiguous, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, outcome, reason := identify(tt.cands, tt.hint)
			assert.Equal(t, tt.want, outcome)
			assert.Equal(t, tt.reason, reason)
			if tt.who != nil {
				assert.Equal(t, tt.who.ID, got.ID)
			} else {
				assert.Equal(t, uuid.Nil, got.ID)
			}
		})
	}
}

func TestNameTokens(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want []string
	}{
		{"", []string{}},
		{"  ", []string{}},
		{"Ana", []string{"ana"}},
		{"JOÃO  da   Silva", []string{"joao", "da", "silva"}},
		{"Ângela-Maria D'Ávila", []string{"angela", "maria", "d", "avila"}},
		{"Conceição Ñandú Über", []string{"conceicao", "nandu", "uber"}},
		{"Zé 2 (3)", []string{"ze"}},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, nameTokens(tt.in), tt.in)
	}
}

func TestCanChangeAt(t *testing.T) {
	t.Parallel()
	now := time.Date(2030, 3, 4, 10, 0, 0, 0, time.UTC)
	two := 120 * time.Minute
	tests := []struct {
		name   string
		starts time.Time
		notice time.Duration
		want   bool
	}{
		{"3 horas antes", now.Add(3 * time.Hour), two, true},
		{"2h01 antes", now.Add(2*time.Hour + time.Minute), two, true},
		{"exatamente 2h antes vale", now.Add(2 * time.Hour), two, true},
		{"2h menos 1 nanossegundo não vale", now.Add(2*time.Hour - time.Nanosecond), two, false},
		{"1h59 antes", now.Add(time.Hour + 59*time.Minute), two, false},
		{"1 minuto antes", now.Add(time.Minute), two, false},
		{"já começou", now.Add(-time.Minute), two, false},
		{"agora", now, two, false},
		{"antecedência zero: 1 segundo antes vale", now.Add(time.Second), 0, true},
		{"antecedência zero: agora não vale", now, 0, false},
		{"antecedência zero: passado não vale", now.Add(-time.Second), 0, false},
		{"antecedência de 1 dia, exata", now.Add(24 * time.Hour), 24 * time.Hour, true},
		{"antecedência de 1 dia, faltando 1 min", now.Add(24*time.Hour - time.Minute), 24 * time.Hour, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, canChangeAt(tt.starts, now, tt.notice), tt.name)
	}
}

func TestConfirmationExpired(t *testing.T) {
	t.Parallel()
	exp := time.Date(2030, 3, 4, 10, 10, 0, 0, time.UTC)
	assert.False(t, confirmationExpired(exp, exp.Add(-time.Nanosecond)))
	assert.True(t, confirmationExpired(exp, exp), "no instante de expiração já expirou")
	assert.True(t, confirmationExpired(exp, exp.Add(time.Nanosecond)))
}

func TestValidateNotice(t *testing.T) {
	t.Parallel()
	for _, ok := range []int{0, 1, DefaultChangeNoticeMinutes, 1440, MaxChangeNoticeMinutes} {
		assert.NoError(t, validateNotice(ok), ok)
	}
	for _, bad := range []int{-1, MaxChangeNoticeMinutes + 1, 1 << 30, -1 << 30} {
		err := validateNotice(bad)
		var he *httpx.Error
		require.ErrorAs(t, err, &he, bad)
		assert.Equal(t, 422, he.Status)
		assert.Contains(t, he.Fields, "change_notice_minutes")
	}
}

func TestPatientEditable(t *testing.T) {
	t.Parallel()
	for _, s := range []appointments.Status{appointments.StatusScheduled, appointments.StatusConfirmed} {
		assert.True(t, patientEditable(appointments.Appointment{Status: s}), s)
		assert.False(t, patientEditable(appointments.Appointment{Status: s, Maintenance: true}), "manutenção de plano: "+string(s))
	}
	for _, s := range []appointments.Status{
		appointments.StatusCheckedIn, appointments.StatusInTreatment, appointments.StatusCompleted,
		appointments.StatusCancelled, appointments.StatusNoShow,
	} {
		assert.False(t, patientEditable(appointments.Appointment{Status: s}), s)
	}
}

func rng(weekday time.Weekday, opens, closes time.Duration) clinichours.Range {
	return clinichours.Range{Weekday: weekday, OpensAt: opens, ClosesAt: closes}
}

func TestCandidateStarts(t *testing.T) {
	t.Parallel()
	loc := br.SaoPaulo
	h := time.Hour
	// 2030-03-04 é segunda-feira.
	monday := time.Date(2030, 3, 4, 0, 0, 0, 0, time.UTC)
	hours := []clinichours.Range{
		rng(time.Monday, 13*h, 14*h+30*time.Minute), // fora de ordem de propósito
		rng(time.Monday, 8*h, 9*h),
		rng(time.Tuesday, 8*h, 9*h),
	}
	at := func(day, hour, min int) time.Time { return time.Date(2030, 3, day, hour, min, 0, 0, loc) }
	before := time.Date(2030, 3, 1, 0, 0, 0, 0, loc)

	t.Run("grade de 30 min por faixa, em ordem", func(t *testing.T) {
		t.Parallel()
		got := candidateStarts(hours, loc, monday, 1, 30*time.Minute, before)
		assert.Equal(t, []time.Time{at(4, 8, 0), at(4, 8, 30), at(4, 13, 0), at(4, 13, 30), at(4, 14, 0)}, got)
	})
	t.Run("consulta de 1h cabe só se termina até o fechamento", func(t *testing.T) {
		t.Parallel()
		got := candidateStarts(hours, loc, monday, 1, time.Hour, before)
		assert.Equal(t, []time.Time{at(4, 8, 0), at(4, 13, 0), at(4, 13, 30)}, got)
	})
	t.Run("vários dias, só os dias com faixa", func(t *testing.T) {
		t.Parallel()
		got := candidateStarts(hours, loc, monday, 3, 30*time.Minute, before)
		assert.Len(t, got, 5+2, "segunda 5, terça 2, quarta nenhum")
		assert.Equal(t, at(5, 8, 30), got[len(got)-1])
	})
	t.Run("só horários depois de after, exclusivo", func(t *testing.T) {
		t.Parallel()
		got := candidateStarts(hours, loc, monday, 1, 30*time.Minute, at(4, 8, 30))
		assert.Equal(t, []time.Time{at(4, 13, 0), at(4, 13, 30), at(4, 14, 0)}, got)
	})
	t.Run("a data é lida como está, no fuso da clínica", func(t *testing.T) {
		t.Parallel()
		// 2030-03-04T23:00 em São Paulo ainda é segunda-feira.
		got := candidateStarts(hours, loc, time.Date(2030, 3, 4, 23, 0, 0, 0, loc), 1, 30*time.Minute, before)
		assert.Equal(t, at(4, 8, 0), got[0])
	})
	t.Run("sem horário cadastrado, sem horários", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, candidateStarts(nil, loc, monday, 7, 30*time.Minute, before))
	})
	t.Run("faixas duplicadas não repetem horário", func(t *testing.T) {
		t.Parallel()
		dup := []clinichours.Range{rng(time.Monday, 8*h, 9*h), rng(time.Monday, 8*h, 9*h)}
		assert.Len(t, candidateStarts(dup, loc, monday, 1, 30*time.Minute, before), 2)
	})
}

func TestPickAndBusy(t *testing.T) {
	t.Parallel()
	d1, d2, r1, r2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	start := time.Date(2030, 3, 4, 8, 0, 0, 0, time.UTC)
	end := start.Add(30 * time.Minute)
	block := func(d, r uuid.UUID, s, e time.Time) busyBlock {
		return busyBlock{DentistID: d, RoomID: r, Start: s, End: e}
	}

	tests := []struct {
		name     string
		busy     []busyBlock
		dentists []uuid.UUID
		rooms    []uuid.UUID
		wantD    uuid.UUID
		wantR    uuid.UUID
		ok       bool
	}{
		{"tudo livre: o primeiro de cada", nil, []uuid.UUID{d1, d2}, []uuid.UUID{r1, r2}, d1, r1, true},
		{"dentista ocupado: o segundo", []busyBlock{block(d1, r2, start, end)}, []uuid.UUID{d1, d2}, []uuid.UUID{r1, r2}, d2, r1, true},
		{"sala ocupada por outro dentista: a segunda", []busyBlock{block(d2, r1, start, end)}, []uuid.UUID{d1}, []uuid.UUID{r1, r2}, d1, r2, true},
		{"único dentista ocupado", []busyBlock{block(d1, r2, start, end)}, []uuid.UUID{d1}, []uuid.UUID{r1}, uuid.Nil, r1, false},
		{"única sala ocupada", []busyBlock{block(d2, r1, start, end)}, []uuid.UUID{d1}, []uuid.UUID{r1}, d1, uuid.Nil, false},
		{"bloco que termina quando começa não conflita", []busyBlock{block(d1, r1, start.Add(-time.Hour), start)}, []uuid.UUID{d1}, []uuid.UUID{r1}, d1, r1, true},
		{"bloco que começa quando termina não conflita", []busyBlock{block(d1, r1, end, end.Add(time.Hour))}, []uuid.UUID{d1}, []uuid.UUID{r1}, d1, r1, true},
		{"bloco sobreposto por 1 ns conflita", []busyBlock{block(d1, r1, end.Add(-time.Nanosecond), end.Add(time.Hour))}, []uuid.UUID{d1}, []uuid.UUID{r1}, uuid.Nil, uuid.Nil, false},
		{"bloco que contém o horário conflita", []busyBlock{block(d1, r1, start.Add(-time.Hour), end.Add(time.Hour))}, []uuid.UUID{d1}, []uuid.UUID{r1}, uuid.Nil, uuid.Nil, false},
		{"sem dentista", nil, nil, []uuid.UUID{r1}, uuid.Nil, r1, false},
		{"sem sala", nil, []uuid.UUID{d1}, nil, d1, uuid.Nil, false},
	}
	for _, tt := range tests {
		d, r, ok := pick(start, end, tt.dentists, tt.rooms, tt.busy)
		assert.Equal(t, tt.ok, ok, tt.name)
		if tt.ok {
			assert.Equal(t, tt.wantD, d, tt.name)
			assert.Equal(t, tt.wantR, r, tt.name)
		}
	}

	t.Run("busyFrom ignora cancelada e a consulta excluída", func(t *testing.T) {
		t.Parallel()
		keep := appointments.Appointment{ID: uuid.New(), Status: appointments.StatusNoShow, Schedule: appointments.Schedule{DentistID: d1, RoomID: r1, StartsAt: start, EndsAt: end}}
		cancelled := appointments.Appointment{ID: uuid.New(), Status: appointments.StatusCancelled}
		self := appointments.Appointment{ID: uuid.New(), Status: appointments.StatusScheduled}
		got := busyFrom([]appointments.Appointment{keep, cancelled, self}, self.ID)
		assert.Equal(t, []busyBlock{{DentistID: d1, RoomID: r1, Start: start, End: end}}, got)
	})
}

func TestSummary(t *testing.T) {
	t.Parallel()
	loc := br.SaoPaulo
	cur := time.Date(2030, 3, 4, 17, 0, 0, 0, time.UTC) // 14:00 em São Paulo, segunda-feira
	next := time.Date(2030, 3, 8, 17, 30, 0, 0, time.UTC)
	assert.Equal(t, "Agendar consulta com Dra. Lia em sexta-feira, 08/03/2030 às 14:30.", summary(OpSchedule, time.Time{}, next, "Dra. Lia", loc))
	assert.Equal(t, "Cancelar a consulta com Dra. Lia de segunda-feira, 04/03/2030 às 14:00.", summary(OpCancel, cur, time.Time{}, "Dra. Lia", loc))
	assert.Equal(t, "Remarcar a consulta com Dra. Lia de segunda-feira, 04/03/2030 às 14:00 para sexta-feira, 08/03/2030 às 14:30.", summary(OpReschedule, cur, next, "Dra. Lia", loc))
	assert.Equal(t, "domingo, 03/03/2030 às 09:05", when(time.Date(2030, 3, 3, 12, 5, 0, 0, time.UTC), loc))
}

func TestWriteError(t *testing.T) {
	t.Parallel()
	other := appointments.Appointment{PatientName: "Fulano de Tal"}
	for _, in := range []error{
		&appointments.ConflictError{Message: "A sala já tem consulta neste horário", Conflict: other},
		appointments.ErrSlotTaken,
	} {
		assert.Same(t, ErrSlotUnavailable, writeError(in), "o conflito não leva a consulta de outro paciente")
	}
	for _, in := range []error{appointments.ErrChanged, appointments.ErrFinal, appointments.ErrInvalidTransition} {
		assert.Same(t, ErrChangedMeanwhile, writeError(in))
	}
	assert.Same(t, ErrTooLate, writeError(ErrTooLate), "outros erros passam")
}

func TestChangeable(t *testing.T) {
	t.Parallel()
	now := time.Date(2030, 3, 4, 10, 0, 0, 0, time.UTC)
	appt := func(s appointments.Status, in time.Duration) appointments.Appointment {
		return appointments.Appointment{Status: s, Schedule: appointments.Schedule{StartsAt: now.Add(in)}}
	}
	notice := 2 * time.Hour
	assert.NoError(t, changeable(appt(appointments.StatusScheduled, 2*time.Hour), now, notice))
	assert.NoError(t, changeable(appt(appointments.StatusConfirmed, 5*time.Hour), now, notice))
	assert.Same(t, ErrTooLate, changeable(appt(appointments.StatusScheduled, 2*time.Hour-time.Second), now, notice))
	assert.Same(t, ErrNotChangeable, changeable(appt(appointments.StatusCheckedIn, 5*time.Hour), now, notice))
	maint := appt(appointments.StatusScheduled, 5*time.Hour)
	maint.Maintenance = true
	assert.Same(t, ErrNotChangeable, changeable(maint, now, notice))
	// Fora do status editável, o erro é o de status mesmo com o prazo vencido.
	assert.Same(t, ErrNotChangeable, changeable(appt(appointments.StatusCompleted, -time.Hour), now, notice))
}
