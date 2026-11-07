// Package selfschedule é a base do autoatendimento de agenda por canal de
// mensagens (ex.: WhatsApp): identifica clínica e paciente, consulta horários
// e a próxima consulta e agenda, cancela e remarca com confirmação do
// paciente. Não conhece provedor de IA nem transporte: quem chama é um
// adaptador do servidor, e este pacote impõe clínica, paciente, prazo e
// confirmação. Nunca devolve prontuário, notas, motivo clínico, procedimentos
// nem documentos (docs/adr/0006-autoatendimento-agenda.md).
package selfschedule

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinichours"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

const (
	// DefaultChangeNoticeMinutes espelha o default de clinics.change_notice_minutes.
	DefaultChangeNoticeMinutes = 120
	// MaxChangeNoticeMinutes é a maior antecedência configurável (7 dias).
	MaxChangeNoticeMinutes = 7 * 24 * 60

	// SlotDuration é a duração de uma consulta nova agendada pelo paciente.
	SlotDuration = 30 * time.Minute
	// slotStep é o passo da grade de horários, a partir da abertura.
	slotStep = 30 * time.Minute
	// ConfirmationTTL é quanto tempo o paciente tem para confirmar.
	ConfirmationTTL = 10 * time.Minute

	// MaxSlotDays é a maior janela de busca de horários.
	MaxSlotDays = 14
	// maxBookingAhead é até quando o paciente pode marcar.
	maxBookingAhead = 90 * 24 * time.Hour
	// maxSlots limita os horários devolvidos (os mais próximos).
	maxSlots = 40
	// upcomingScan é quantas consultas futuras NextAppointment examina.
	upcomingScan = 50
)

// Operation é o que o paciente confirma.
type Operation string

// Espelham o check de self_service_confirmations.operation.
const (
	OpSchedule   Operation = "schedule"
	OpCancel     Operation = "cancel"
	OpReschedule Operation = "reschedule"
)

// Outcome é o resultado da identificação.
type Outcome string

const (
	// Identified: há um paciente; use Resolution.Identity.
	Identified Outcome = "identified"
	// NeedName: o telefone é de mais de uma ficha; peça nome e sobrenome e
	// chame Resolve de novo com eles. Nada da agenda é exposto.
	NeedName Outcome = "need_name"
	// Handoff: encaminhe à recepção. Nada da agenda é exposto e nenhum
	// paciente é criado.
	Handoff Outcome = "handoff"
)

// HandoffReason é o motivo do encaminhamento, só para registro e triagem da
// recepção. A mensagem ao paciente deve ser a mesma em todos, para a
// resposta não revelar se o telefone existe no cadastro.
type HandoffReason string

const (
	ReasonUnknownPhone HandoffReason = "unknown_phone"
	ReasonInvalidPhone HandoffReason = "invalid_phone"
	ReasonAmbiguous    HandoffReason = "ambiguous"
	ReasonNameMismatch HandoffReason = "name_mismatch"
)

// Identity é a clínica e o paciente de uma conversa. Só Resolve a cria: os
// campos são privados, então nada vindo da IA ou do transporte escolhe a
// clínica ou o paciente de uma operação.
type Identity struct {
	clinicID  uuid.UUID
	patientID uuid.UUID
}

func (i Identity) ClinicID() uuid.UUID  { return i.clinicID }
func (i Identity) PatientID() uuid.UUID { return i.patientID }

// Resolution é o resultado de Resolve.
type Resolution struct {
	Outcome  Outcome
	Identity Identity      // só em Identified
	Reason   HandoffReason // só em Handoff
}

// Settings são as regras da clínica para o autoatendimento.
type Settings struct {
	// ChangeNoticeMinutes: minutos mínimos entre agora e o início da consulta
	// para o paciente cancelar ou remarcar.
	ChangeNoticeMinutes int
}

// AppointmentView é a consulta como o paciente a vê: só horário e dentista.
// Sala, motivo, notas, procedimentos e documentos nunca entram aqui.
type AppointmentView struct {
	ID          uuid.UUID
	StartsAt    time.Time
	EndsAt      time.Time
	DentistName string
	Status      appointments.Status
	// CanChange: o paciente ainda pode cancelar ou remarcar (status, prazo).
	CanChange bool
}

// Slot é um horário livre para consulta nova ou remarcação.
type Slot struct {
	StartsAt time.Time
	EndsAt   time.Time
}

// SlotRequest pede horários livres. FromDate usa só ano, mês e dia (no fuso
// da clínica). Com ForAppointmentID (remarcação) só aparecem horários do
// mesmo dentista, com a duração da consulta, ignorando a própria consulta.
type SlotRequest struct {
	FromDate         time.Time
	Days             int
	ForAppointmentID *uuid.UUID
}

// Proposal é a operação pendente de confirmação do paciente. Summary é o
// texto para mostrar a ele, gerado aqui: o transporte deve exibir esse texto
// e não uma paráfrase da IA, para o paciente confirmar o que será gravado.
type Proposal struct {
	ConfirmationID uuid.UUID
	Operation      Operation
	ExpiresAt      time.Time
	// Appointment é a consulta afetada (cancelamento e remarcação).
	Appointment *AppointmentView
	// StartsAt e EndsAt são o novo horário (agendamento e remarcação).
	StartsAt    time.Time
	EndsAt      time.Time
	DentistName string
	Summary     string
}

// Result é o que Confirm executou.
type Result struct {
	Operation   Operation
	Appointment AppointmentView
}

var (
	ErrUnknownDestination = httpx.NotFound("Destino do canal não cadastrado")
	ErrDestinationTaken   = httpx.Conflict("Este destino já está vinculado a uma clínica")

	ErrSlotUnavailable  = httpx.Conflict("Horário indisponível")
	ErrPatientBusy      = httpx.Conflict("O paciente já tem uma consulta neste horário")
	ErrSameSlot         = httpx.Conflict("Escolha um horário diferente do atual")
	ErrNotChangeable    = httpx.Conflict("Esta consulta não pode ser alterada pelo atendimento automático")
	ErrTooLate          = httpx.Conflict("O prazo para alterar esta consulta já passou")
	ErrChangedMeanwhile = httpx.Conflict("A consulta foi alterada por outra pessoa")
	ErrNoUpcoming       = httpx.NotFound("Nenhuma consulta futura")

	ErrConfirmationNotFound = httpx.NotFound("Confirmação não encontrada")
	ErrConfirmationExpired  = httpx.Conflict("A confirmação expirou")
	ErrConfirmationUsed     = httpx.Conflict("A confirmação já foi usada")
)

// patientEditable: o paciente só mexe em consulta ainda agendada ou
// confirmada e que não seja manutenção de plano (essas ficam com a recepção).
func patientEditable(a appointments.Appointment) bool {
	return !a.Maintenance && (a.Status == appointments.StatusScheduled || a.Status == appointments.StatusConfirmed)
}

// canChangeAt diz se ainda dá para alterar a consulta: ela começa no
// futuro e faltam pelo menos notice (exatamente notice ainda vale).
func canChangeAt(startsAt, now time.Time, notice time.Duration) bool {
	return startsAt.After(now) && startsAt.Sub(now) >= notice
}

// confirmationExpired: a confirmação vale até expiresAt, exclusive.
func confirmationExpired(expiresAt, now time.Time) bool {
	return !now.Before(expiresAt)
}

// validateNotice confere os minutos da configuração.
func validateNotice(minutes int) error {
	if minutes < 0 || minutes > MaxChangeNoticeMinutes {
		return httpx.ValidationError(map[string]string{
			"change_notice_minutes": fmt.Sprintf("Deve ser entre 0 e %d", MaxChangeNoticeMinutes),
		})
	}
	return nil
}

// identify escolhe o paciente entre as fichas do telefone. Uma ficha basta
// (o nome não conta); com várias, só nome e sobrenome informados que casem
// com exatamente uma ficha identificam; sem nome pede-se o nome; nome que
// não casa com nenhuma, ou casa com mais de uma (homônimos), vai à recepção.
func identify(cands []patients.Patient, nameHint string) (patients.Patient, Outcome, HandoffReason) {
	switch len(cands) {
	case 0:
		return patients.Patient{}, Handoff, ReasonUnknownPhone
	case 1:
		return cands[0], Identified, ""
	}
	hint := nameTokens(nameHint)
	if len(hint) < 2 {
		return patients.Patient{}, NeedName, ""
	}
	var match []patients.Patient
	for _, p := range cands {
		if nameMatches(hint, p) {
			match = append(match, p)
		}
	}
	switch len(match) {
	case 0:
		return patients.Patient{}, Handoff, ReasonNameMismatch
	case 1:
		return match[0], Identified, ""
	}
	return patients.Patient{}, Handoff, ReasonAmbiguous
}

// nameMatches: primeiro e último nome do pedido iguais aos do nome civil ou
// do nome social da ficha, sem diferenciar maiúsculas nem acentos.
func nameMatches(hint []string, p patients.Patient) bool {
	names := []string{p.FullName}
	if p.SocialName != nil {
		names = append(names, *p.SocialName)
	}
	for _, n := range names {
		t := nameTokens(n)
		if len(t) > 0 && t[0] == hint[0] && t[len(t)-1] == hint[len(hint)-1] {
			return true
		}
	}
	return false
}

var accents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n",
)

// nameTokens quebra o nome em palavras minúsculas e sem acento; pontuação
// separa palavras.
func nameTokens(s string) []string {
	s = accents.Replace(strings.ToLower(s))
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
}

// candidateStarts lista os inícios possíveis de consultas de duration nos
// days dias a partir da data from (ano, mês e dia lidos como estão), dentro
// das faixas de funcionamento, na grade de slotStep a partir da abertura e
// depois de after. Em ordem de horário.
func candidateStarts(hours []clinichours.Range, loc *time.Location, from time.Time, days int, duration time.Duration, after time.Time) []time.Time {
	y, m, d := from.Date()
	var out []time.Time
	for i := range days {
		day := time.Date(y, m, d+i, 12, 0, 0, 0, loc)
		dy, dm, dd := day.Date()
		for _, r := range hours {
			if r.Weekday != day.Weekday() {
				continue
			}
			for off := r.OpensAt; off+duration <= r.ClosesAt; off += slotStep {
				t := time.Date(dy, dm, dd, int(off/time.Hour), int(off%time.Hour/time.Minute), 0, 0, loc)
				if t.After(after) {
					out = append(out, t)
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b time.Time) int { return a.Compare(b) })
	return slices.CompactFunc(out, func(a, b time.Time) bool { return a.Equal(b) })
}

// busyBlock é um intervalo ocupado de um dentista e de uma sala.
type busyBlock struct {
	DentistID, RoomID uuid.UUID
	Start, End        time.Time
}

// busyFrom converte as consultas em blocos ocupados, ignorando as
// canceladas (a regra das restrições de exclusão do banco) e a consulta
// exclude.
func busyFrom(as []appointments.Appointment, exclude uuid.UUID) []busyBlock {
	var out []busyBlock
	for _, a := range as {
		if a.Status == appointments.StatusCancelled || a.ID == exclude {
			continue
		}
		out = append(out, busyBlock{DentistID: a.DentistID, RoomID: a.RoomID, Start: a.StartsAt, End: a.EndsAt})
	}
	return out
}

// pick devolve o primeiro dentista e a primeira sala, na ordem dada, sem
// bloco ocupado que sobreponha [start, end). Dentista e sala conflitam
// cada um por si, como nas restrições do banco.
func pick(start, end time.Time, dentists, rooms []uuid.UUID, busy []busyBlock) (dentist, room uuid.UUID, ok bool) {
	overlap := func(b busyBlock) bool { return start.Before(b.End) && end.After(b.Start) }
	free := func(ids []uuid.UUID, key func(busyBlock) uuid.UUID) (uuid.UUID, bool) {
		for _, id := range ids {
			if !slices.ContainsFunc(busy, func(b busyBlock) bool { return key(b) == id && overlap(b) }) {
				return id, true
			}
		}
		return uuid.Nil, false
	}
	dentist, okD := free(dentists, func(b busyBlock) uuid.UUID { return b.DentistID })
	room, okR := free(rooms, func(b busyBlock) uuid.UUID { return b.RoomID })
	return dentist, room, okD && okR
}

var weekdays = [...]string{"domingo", "segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado"}

// when formata o instante no fuso da clínica: "sexta-feira, 13/11/2026 às 14:30".
func when(t time.Time, loc *time.Location) string {
	t = t.In(loc)
	return fmt.Sprintf("%s, %s às %s", weekdays[t.Weekday()], t.Format("02/01/2006"), t.Format("15:04"))
}

// summary é o texto de confirmação mostrado ao paciente.
func summary(op Operation, current, next time.Time, dentist string, loc *time.Location) string {
	switch op {
	case OpSchedule:
		return fmt.Sprintf("Agendar consulta com %s em %s.", dentist, when(next, loc))
	case OpCancel:
		return fmt.Sprintf("Cancelar a consulta com %s de %s.", dentist, when(current, loc))
	default:
		return fmt.Sprintf("Remarcar a consulta com %s de %s para %s.", dentist, when(current, loc), when(next, loc))
	}
}
