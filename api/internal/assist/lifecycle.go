package assist

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

const (
	// sessionIdleTTL é quanto a sessão vive sem uma mensagem nova.
	sessionIdleTTL = 30 * time.Minute
	// sessionMaxLifetime vale mesmo que a pessoa continue escrevendo.
	sessionMaxLifetime = 2 * time.Hour
	maxNameHintRunes   = 80
	maxSummaryRunes    = 500
	maxReplyRunes      = 2_000
	maxRememberedCalls = 32
	maxCallIDBytes     = 128
)

// sessionAlive: o instante expires ainda vale; o igual já está vencido.
// A vida máxima usa a mesma borda.
func sessionAlive(now, created, expires time.Time) bool {
	if !now.Before(expires) {
		return false
	}
	return now.Before(created.Add(sessionMaxLifetime))
}

// sessionExpiry é o menor entre ociosidade e vida máxima.
func sessionExpiry(now, created time.Time) time.Time {
	idle := now.Add(sessionIdleTTL)
	abs := created.Add(sessionMaxLifetime)
	if idle.Before(abs) {
		return idle
	}
	return abs
}

// messageFingerprint identifica a reentrega da mesma mensagem sem gravar o texto.
func messageFingerprint(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func callIDAllowed(id string) bool {
	return len(id) > 0 && len(id) <= maxCallIDBytes
}

func canRememberCall(n int) bool {
	return n < maxRememberedCalls
}

// pendingOpen: a proposta só continua se o relógio ainda está antes do prazo.
func pendingOpen(has bool, expires, now time.Time) bool {
	return has && now.Before(expires)
}

// shouldReplay trata texto idêntico como reentrega, menos quando a sessão
// espera o nome: a segunda mensagem, mesmo repetida, é a resposta.
func shouldReplay(awaitingName bool, fingerprint, reply string, outcome Outcome, text string) (Reply, bool) {
	if awaitingName {
		return Reply{}, false
	}
	return replayReply(fingerprint, reply, outcome, text)
}

// replayReply devolve a resposta já gravada quando o texto é o mesmo.
// Não há efeito novo: o chamador não pode tratar isso como confirmação nova.
func replayReply(fingerprint, reply string, outcome Outcome, text string) (Reply, bool) {
	if reply == "" || fingerprint == "" || messageFingerprint(text) != fingerprint {
		return Reply{}, false
	}
	return Reply{Text: reply, Outcome: storedOutcome(outcome)}, true
}

// rememberedResult é o que uma chamada já executada devolve depois de
// recarregar a sessão. Não traz o resultado antigo.
func rememberedResult(id string, isError bool) ai.ToolResult {
	if isError {
		return toolErr(id, "already_handled", "Chamada já processada")
	}
	return toolOK(id, `{"status":"already_handled"}`)
}

func storedOutcome(o Outcome) Outcome {
	if o == OutcomeHandoff {
		return OutcomeHandoff
	}
	return OutcomeReply
}

// durableProposal copia só o que a sessão pode guardar. Nome do dentista,
// status e o restante da consulta ficam de fora; o Summary já é o texto
// do servidor.
func durableProposal(p *selfschedule.Proposal) *selfschedule.Proposal {
	if p == nil {
		return nil
	}
	out := &selfschedule.Proposal{
		ConfirmationID: p.ConfirmationID,
		Operation:      p.Operation,
		ExpiresAt:      p.ExpiresAt,
		StartsAt:       p.StartsAt,
		Summary:        capRunes(p.Summary, maxSummaryRunes),
	}
	if p.Appointment != nil && p.Appointment.ID != uuid.Nil {
		out.Appointment = &selfschedule.AppointmentView{ID: p.Appointment.ID}
	}
	return out
}
