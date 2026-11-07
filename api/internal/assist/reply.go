package assist

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

const (
	msgEmpty      = "Envie uma mensagem de texto para continuar."
	msgTooLong    = "Mensagem longa demais. Envie um pedido mais curto."
	msgNeedName   = "Há mais de um cadastro neste telefone. Responda só com nome e sobrenome, como estão no cadastro."
	msgIdentified = "Cadastro localizado. Posso consultar horários, ver sua próxima consulta, agendar, cancelar ou remarcar."
	// msgHandoff é o mesmo texto para todo encaminhamento por dúvida de
	// identidade: a resposta não revela se o telefone existe no cadastro.
	msgHandoff    = "Não consegui localizar seu cadastro com segurança. Vou encaminhar você para a recepção, que continua o atendimento."
	msgHelp       = "Posso consultar horários, ver sua próxima consulta, agendar, cancelar ou remarcar."
	msgDeclined   = "Proposta descartada. Nada foi alterado na agenda."
	msgExpired    = "A confirmação expirou. Nada foi alterado. Se quiser, peça de novo."
	msgUnsafe     = "Não consegui concluir com segurança. Vou encaminhar você para a recepção."
	msgFailed     = "Não consegui concluir esse pedido. Pode reformular ou falar com a recepção."
	msgNoUpcoming = "Você não tem consulta futura."
	msgNoSlots    = "Não há horários livres nesse período."
)

// decision é o que fazer com a mensagem quando já existe (ou não) uma
// proposta pendente. O modelo não participa desta escolha.
type decision int

const (
	decisionTalk decision = iota
	decisionConfirm
	decisionDecline
	decisionAbandon
)

func decide(pending bool, text string) decision {
	if !pending {
		return decisionTalk
	}
	switch {
	case isAffirmative(text):
		return decisionConfirm
	case isDecline(text):
		return decisionDecline
	default:
		return decisionAbandon
	}
}

var accents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n",
)

// normalizeUtterance reduz a mensagem a palavras minúsculas, sem acento e
// sem pontuação nas pontas, para o aceite ser explícito e só isso.
func normalizeUtterance(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ToLower(s)
	s = accents.Replace(s)
	s = strings.Trim(s, " \t\r\n\"'`“”«»")
	s = strings.TrimRight(s, ".!?,;:")
	return strings.Join(strings.Fields(s), " ")
}

func isAffirmative(s string) bool {
	switch normalizeUtterance(s) {
	case "sim", "confirmo", "confirmar", "pode confirmar":
		return true
	default:
		return false
	}
}

func isDecline(s string) bool {
	switch normalizeUtterance(s) {
	case "nao", "nao confirmo", "desistir":
		return true
	default:
		return false
	}
}

var weekdays = [...]string{
	"domingo", "segunda-feira", "terça-feira", "quarta-feira",
	"quinta-feira", "sexta-feira", "sábado",
}

func when(t time.Time) string {
	t = t.In(br.SaoPaulo)
	return fmt.Sprintf("%s, %s às %s", weekdays[t.Weekday()], t.Format("02/01/2006"), t.Format("15:04"))
}

// proposalMessage é o que o paciente confirma: o Summary do servidor, mais
// uso único, validade e a nova conferência. Não inclui o texto do modelo.
func proposalMessage(p selfschedule.Proposal) string {
	exp := p.ExpiresAt.In(br.SaoPaulo).Format("02/01/2006 às 15:04")
	return p.Summary + " Responda SIM para confirmar exatamente esta operação. " +
		"A confirmação é de uso único e vale até " + exp + " (horário de Brasília). " +
		"O servidor confere de novo o prazo e o horário no momento do SIM."
}

func resultMessage(r selfschedule.Result) string {
	switch r.Operation {
	case selfschedule.OpSchedule:
		return fmt.Sprintf("Consulta agendada com %s em %s.", r.Appointment.DentistName, when(r.Appointment.StartsAt))
	case selfschedule.OpCancel:
		return fmt.Sprintf("Consulta com %s de %s cancelada.", r.Appointment.DentistName, when(r.Appointment.StartsAt))
	case selfschedule.OpReschedule:
		return fmt.Sprintf("Consulta com %s remarcada para %s.", r.Appointment.DentistName, when(r.Appointment.StartsAt))
	default:
		return "Operação concluída. Nada além do que foi confirmado foi alterado."
	}
}

func slotsMessage(slots []selfschedule.Slot) string {
	if len(slots) == 0 {
		return msgNoSlots
	}
	n := len(slots)
	if n > 10 {
		n = 10
	}
	var b strings.Builder
	b.WriteString("Horários livres:")
	for i := range n {
		b.WriteString("\n- ")
		b.WriteString(when(slots[i].StartsAt))
	}
	if len(slots) > n {
		fmt.Fprintf(&b, "\nE mais %d horário(s).", len(slots)-n)
	}
	return b.String()
}

func nextMessage(v selfschedule.AppointmentView) string {
	return fmt.Sprintf("Próxima consulta com %s em %s (%s).", v.DentistName, when(v.StartsAt), statusLabel(v.Status))
}

func statusLabel(s appointments.Status) string {
	switch s {
	case appointments.StatusScheduled:
		return "agendada"
	case appointments.StatusConfirmed:
		return "confirmada"
	default:
		return "em acompanhamento"
	}
}

func capRunes(s string, max int) string {
	if max < 1 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max])
}

func messageTooLong(s string, max int) bool {
	return utf8.RuneCountInString(s) > max
}
