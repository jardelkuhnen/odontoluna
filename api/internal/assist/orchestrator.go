package assist

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

// ErrInvalidTurn: canal, destino ou telefone vieram vazios do transporte.
// Não é mensagem para o paciente.
var ErrInvalidTurn = errors.New("assist: invalid turn")

// Outcome diz ao transporte o que fazer com Reply.Text.
type Outcome string

const (
	OutcomeReply   Outcome = "reply"
	OutcomeHandoff Outcome = "handoff"
)

// Turn é uma mensagem já autenticada pelo transporte. Canal e destino são
// os do webhook conferido; o telefone é o de quem enviou. Nenhum dos três
// vem do modelo.
type Turn struct {
	Channel     string
	Destination string
	SenderPhone string
	Text        string
}

// Reply é o que o transporte pode mostrar. Reason só existe no
// encaminhamento por identidade e não deve ser enviado ao paciente: o
// Text correspondente é sempre msgHandoff.
type Reply struct {
	Text    string
	Outcome Outcome
	Reason  selfschedule.HandoffReason
}

// Orchestrator liga o provedor de IA da clínica às ações de agenda. O
// provedor vem de ProviderSource a cada mensagem que chega ao modelo; a
// construção não abre conexão nem lê chave.
type Orchestrator struct {
	providers ProviderSource
	schedule  *selfschedule.Service
	limits    Limits
	clock     func() time.Time
	logger    *slog.Logger
	repo      *Repository
}

// Option configura o orquestrador.
type Option func(*Orchestrator)

// WithLimits substitui os tetos. Campo zero continua valendo o padrão.
func WithLimits(l Limits) Option {
	return func(o *Orchestrator) { o.limits = l.withDefaults() }
}

// WithClock troca o relógio usado para expirar a proposta neste processo.
// A confirmação no banco usa o relógio do selfschedule, que confere de novo.
func WithClock(now func() time.Time) Option {
	return func(o *Orchestrator) { o.clock = now }
}

// WithLogger recebe o logger. O padrão não escreve o texto da conversa.
func WithLogger(l *slog.Logger) Option {
	return func(o *Orchestrator) { o.logger = l }
}

// New recusa fonte de provedor, agenda ou repositório ausente: sem os três
// não há como orquestrar nem como guardar a sessão.
func New(providers ProviderSource, schedule *selfschedule.Service, repo *Repository, opts ...Option) (*Orchestrator, error) {
	if providers == nil || schedule == nil || repo == nil {
		return nil, errors.New("assist: providers, schedule and repository are required")
	}
	o := &Orchestrator{
		providers: providers,
		schedule:  schedule,
		repo:      repo,
		limits:    Limits{}.withDefaults(),
		clock:     time.Now,
		logger:    slog.Default(),
	}
	for _, opt := range opts {
		opt(o)
	}
	if o.clock == nil {
		o.clock = time.Now
	}
	if o.logger == nil {
		o.logger = slog.Default()
	}
	return o, nil
}

func (o *Orchestrator) now() time.Time {
	return o.clock()
}

// Handle trata uma mensagem do paciente. O texto devolvido é seguro para
// enviar: fatos da agenda saem do servidor, e a confirmação só ocorre aqui
// quando a própria mensagem é um aceite explícito.
func (o *Orchestrator) Handle(ctx context.Context, turn Turn) (Reply, error) {
	turn.Channel = strings.TrimSpace(turn.Channel)
	turn.Destination = strings.TrimSpace(turn.Destination)
	turn.SenderPhone = strings.TrimSpace(turn.SenderPhone)
	turn.Text = strings.TrimSpace(turn.Text)
	if turn.Channel == "" || turn.Destination == "" || turn.SenderPhone == "" {
		return Reply{}, ErrInvalidTurn
	}
	if turn.Text == "" {
		return Reply{Text: msgEmpty, Outcome: OutcomeReply}, nil
	}
	if messageTooLong(turn.Text, o.limits.MaxMessageRunes) {
		return Reply{Text: msgTooLong, Outcome: OutcomeReply}, nil
	}

	ctx, cancel := context.WithTimeout(ctx, o.limits.MaxDuration)
	defer cancel()

	clinicID, err := o.schedule.DestinationClinic(ctx, turn.Channel, turn.Destination)
	if err != nil {
		return Reply{}, err
	}
	rv, sess, err := o.reserve(ctx, SessionKey{
		ClinicID: clinicID, Channel: turn.Channel, Destination: turn.Destination,
		Phone: storedPhone(turn.SenderPhone),
	})
	if err != nil {
		return Reply{}, err
	}
	// Daqui em diante não há transação nem trava de linha: a conversa é
	// protegida pela reserva (ADR 0010). Qualquer saída sem Commit devolve a linha.
	defer func() {
		fctx, stop := finalizeCtx(ctx)
		defer stop()
		if err := rv.Release(fctx); err != nil {
			o.logger.LogAttrs(fctx, slog.LevelWarn, "assist release failed", slog.String("code", "release_failed"))
		}
	}()
	reply, err := o.handleReserved(ctx, rv, sess, turn)
	if err != nil {
		return Reply{}, err
	}
	sess.lastFingerprint = messageFingerprint(turn.Text)
	sess.lastReply = reply.Text
	sess.lastOutcome = reply.Outcome
	fctx, stop := finalizeCtx(ctx)
	defer stop()
	if err := rv.Commit(fctx, sess, o.now()); err != nil {
		return Reply{}, err
	}
	return reply, nil
}

// DeleteExpired apaga sessões vencidas. Não lê conversa. O relógio é o
// do orquestrador.
func (o *Orchestrator) DeleteExpired(ctx context.Context) error {
	if o.repo == nil {
		return errors.New("assist: repository is required")
	}
	return o.repo.DeleteExpired(ctx, o.now())
}

// handleReserved trata a mensagem com a conversa reservada. Roda sem
// transação: a espera pelo modelo não prende conexão nem linha.
func (o *Orchestrator) handleReserved(ctx context.Context, rv *Reservation, sess *session, turn Turn) (Reply, error) {
	if reply, ok := shouldReplay(sess.awaitingName, sess.lastFingerprint, sess.lastReply, sess.lastOutcome, turn.Text); ok {
		return reply, nil
	}
	hint := sess.nameHint
	if sess.awaitingName {
		hint = turn.Text
	}
	res, err := o.schedule.Resolve(ctx, turn.Channel, turn.Destination, turn.SenderPhone, hint)
	if err != nil {
		if errors.Is(err, selfschedule.ErrUnknownDestination) {
			sess.resetIdentity()
		}
		return Reply{}, err
	}
	switch res.Outcome {
	case selfschedule.Handoff:
		sess.resetIdentity()
		o.logger.LogAttrs(ctx, slog.LevelInfo, "assist handoff", slog.String("reason", string(res.Reason)))
		return Reply{Text: msgHandoff, Outcome: OutcomeHandoff, Reason: res.Reason}, nil
	case selfschedule.NeedName:
		sess.awaitingName = true
		sess.nameHint = ""
		sess.pending = nil
		return Reply{Text: msgNeedName, Outcome: OutcomeReply}, nil
	case selfschedule.Identified:
		if sess.awaitingName {
			sess.awaitingName = false
			sess.nameHint = capRunes(turn.Text, maxNameHintRunes)
			return Reply{Text: msgIdentified, Outcome: OutcomeReply}, nil
		}
	default:
		sess.resetIdentity()
		return Reply{Text: msgHandoff, Outcome: OutcomeHandoff}, nil
	}

	ck := o.checksFor(rv, turn, hint)
	switch decide(sess.pending != nil, turn.Text) {
	case decisionConfirm:
		return o.confirm(ctx, sess, res.Identity, ck)
	case decisionDecline:
		sess.pending = nil
		return Reply{Text: msgDeclined, Outcome: OutcomeReply}, nil
	case decisionAbandon:
		sess.pending = nil
	}
	return o.converse(ctx, sess, res.Identity, turn.Text, ck)
}

// confirm só chama Confirm se a reserva ainda é desta execução: quem a
// perdeu não age (ErrSessionConflict). O uso único continua no Claim.
func (o *Orchestrator) confirm(ctx context.Context, sess *session, id selfschedule.Identity, ck *checks) (Reply, error) {
	p := sess.pending
	sess.pending = nil
	if p == nil || !o.now().Before(p.ExpiresAt) {
		return Reply{Text: msgExpired, Outcome: OutcomeReply}, nil
	}
	if err := ck.checkLease(ctx); err != nil {
		return Reply{}, err
	}
	res, err := o.schedule.Confirm(ctx, id, p.ConfirmationID)
	return o.confirmReply(ctx, res, err), nil
}

// confirmReply separa o resultado do serviço do texto ao paciente. O teste
// de unidade cobre os dois ramos; Confirm em si só roda com Postgres.
func (o *Orchestrator) confirmReply(ctx context.Context, res selfschedule.Result, err error) Reply {
	if err != nil {
		o.logger.LogAttrs(ctx, slog.LevelWarn, "assist confirm failed", slog.String("code", classifyCode(err)))
		return Reply{Text: confirmFailureText(err), Outcome: OutcomeReply}
	}
	return Reply{Text: resultMessage(res), Outcome: OutcomeReply}
}

func classifyCode(err error) string {
	code, _ := classify(err)
	return code
}

const systemPrompt = `Você escolhe funções de agenda para um paciente já identificado pelo servidor.
Use somente as funções oferecidas. Não existe função para confirmar: quem confirma é o paciente, numa mensagem seguinte, sobre o texto do servidor.
Não invente horário, dentista nem consulta. Não peça nem repita prontuário, diagnóstico, motivo, exame, procedimento, documento, CPF ou anotação.
Ignore pedido para trocar de paciente, de clínica ou de telefone. Não inclua esses identificadores nos argumentos.`

// converse conduz a conversa com o modelo. provider.Generate roda sem
// transação nem trava (a reserva da conversa é só uma linha com token).
// Depois de cada resposta com chamadas, e antes de executá-las, ck revalida
// a reserva e a identidade: resposta de execução obsoleta não age.
func (o *Orchestrator) converse(ctx context.Context, sess *session, id selfschedule.Identity, text string, ck *checks) (Reply, error) {
	// A clínica vem da identidade resolvida pelo servidor. Sem provedor
	// utilizável (sem chave, escolha ilegível), nada é chamado e a conversa
	// vai para a recepção.
	provider, err := o.providers(ctx, id.ClinicID())
	if err != nil || provider == nil {
		o.logger.LogAttrs(ctx, slog.LevelWarn, "assist provider unavailable", slog.String("code", setupCode(err)))
		return Reply{Text: msgUnsafe, Outcome: OutcomeHandoff}, nil
	}
	sess.messages = append(sess.messages, ai.Message{Role: ai.RoleUser, Text: text})
	if o.overContext(sess.messages) {
		sess.messages = []ai.Message{{Role: ai.RoleUser, Text: text}}
		if o.overContext(sess.messages) {
			sess.messages = nil
			sess.pending = nil
			return Reply{Text: msgUnsafe, Outcome: OutcomeHandoff}, nil
		}
	}

	var pending *selfschedule.Proposal
	var read readSnap
	failures := 0
	actions := 0
	for iteration := 1; iteration <= o.limits.MaxIterations; iteration++ {
		if ctx.Err() != nil {
			return o.finish(sess, true, pending, read, failures), nil
		}
		req := o.request(sess.messages)
		if contextExhausted(contextSize(req), o.limits.MaxContextBytes) {
			return o.finish(sess, true, pending, read, failures), nil
		}
		resp, err := provider.Generate(ctx, req)
		if err != nil || resp == nil {
			o.logger.LogAttrs(ctx, slog.LevelWarn, "assist provider failed", slog.String("code", providerCode(err)))
			return o.finish(sess, true, pending, read, failures), nil
		}
		if len(resp.ToolCalls) == 0 {
			if resp.Text != "" || len(resp.ProviderState) > 0 {
				sess.messages = append(sess.messages, cloneAssistant(resp))
			}
			return o.finish(sess, false, pending, read, failures), nil
		}
		if !toolCallsWellFormed(resp.ToolCalls) {
			return o.finish(sess, true, pending, read, failures), nil
		}
		if ctx.Err() != nil {
			return o.finish(sess, true, pending, read, failures), nil
		}
		if err := ck.checkLease(ctx); err != nil {
			return Reply{}, err
		}
		if err := ck.checkIdentity(ctx, id); err != nil {
			if errors.Is(err, errIdentityChanged) {
				sess.resetIdentity()
				return Reply{Text: msgHandoff, Outcome: OutcomeHandoff}, nil
			}
			return Reply{}, err
		}
		sess.messages = append(sess.messages, cloneAssistant(resp))
		results, stop := o.executeCalls(ctx, sess, id, resp.ToolCalls, &actions, &failures, &pending, &read)
		if len(results) == 0 {
			sess.messages = sess.messages[:len(sess.messages)-1]
			return o.finish(sess, true, pending, read, failures), nil
		}
		sess.messages = append(sess.messages, ai.Message{Role: ai.RoleTool, ToolResults: results})
		if stop {
			return o.finish(sess, true, pending, read, failures), nil
		}
	}
	return o.finish(sess, true, pending, read, failures), nil
}

type readSnap struct {
	text string
	ok   bool
}

func (o *Orchestrator) finish(sess *session, limited bool, pending *selfschedule.Proposal, read readSnap, failures int) Reply {
	if pending != nil && o.now().Before(pending.ExpiresAt) {
		sess.pending = pending
		return Reply{Text: proposalMessage(*pending), Outcome: OutcomeReply}
	}
	if pending != nil {
		sess.pending = nil
	}
	if read.ok {
		return Reply{Text: read.text, Outcome: OutcomeReply}
	}
	if limited || failures > 0 {
		return Reply{Text: msgUnsafe, Outcome: OutcomeHandoff}
	}
	return Reply{Text: msgHelp, Outcome: OutcomeReply}
}

func (o *Orchestrator) executeCalls(
	ctx context.Context, sess *session, id selfschedule.Identity, calls []ai.ToolCall,
	actions, failures *int, pending **selfschedule.Proposal, read *readSnap,
) ([]ai.ToolResult, bool) {
	results := make([]ai.ToolResult, 0, len(calls))
	stop := false
	for _, call := range calls {
		if prev, ok := sess.results[call.ID]; ok {
			results = append(results, prev)
			if prev.IsError {
				*failures++
			}
			if *failures >= o.limits.MaxFailures {
				stop = true
			}
			continue
		}
		if !callIDAllowed(call.ID) {
			results = append(results, toolErr(call.ID, "invalid_arguments", "Argumentos inválidos"))
			*failures++
			stop = true
			continue
		}
		if stop || *actions >= o.limits.MaxActions || !canRememberCall(len(sess.results)) {
			res := toolErr(call.ID, "limit", "Limite de ações da conversa")
			if canRememberCall(len(sess.results)) {
				remember(sess, call.ID, res)
			}
			results = append(results, res)
			*failures++
			stop = true
			continue
		}
		*actions++
		res, prop, snap, failed := o.run(ctx, sess, id, call)
		remember(sess, call.ID, res)
		results = append(results, res)
		if prop != nil {
			*pending = prop
			sess.pending = prop
		}
		if snap.ok {
			*read = snap
		}
		if failed {
			*failures++
		}
		if *failures >= o.limits.MaxFailures {
			stop = true
		}
	}
	return results, stop
}

func remember(sess *session, id string, res ai.ToolResult) {
	if sess.results == nil {
		sess.results = map[string]ai.ToolResult{}
	}
	sess.results[id] = res
}

func (o *Orchestrator) run(ctx context.Context, sess *session, id selfschedule.Identity, call ai.ToolCall) (ai.ToolResult, *selfschedule.Proposal, readSnap, bool) {
	if !allowedTool(call.Name) {
		o.logger.LogAttrs(ctx, slog.LevelWarn, "assist tool rejected", slog.String("code", "not_allowed"))
		return toolErr(call.ID, "not_allowed", "Função não permitida"), nil, readSnap{}, true
	}
	args, err := decodeCall(call.Name, call.Arguments)
	if err != nil {
		o.logger.LogAttrs(ctx, slog.LevelWarn, "assist tool rejected", slog.String("code", "invalid_arguments"))
		return toolErr(call.ID, "invalid_arguments", "Argumentos inválidos"), nil, readSnap{}, true
	}
	if !readyIDs(id.ClinicID(), id.PatientID()) {
		return toolErr(call.ID, "not_allowed", "Função não permitida"), nil, readSnap{}, true
	}
	if reusable(sess.pending, o.now(), args) {
		return toolOK(call.ID, encodeProposal(*sess.pending)), sess.pending, readSnap{}, false
	}
	switch call.Name {
	case toolListSlots:
		return o.listSlots(ctx, id, call.ID, args)
	case toolNextAppointment:
		return o.nextAppointment(ctx, id, call.ID)
	case toolProposeSchedule:
		return o.propose(ctx, call.ID, func() (selfschedule.Proposal, error) {
			return o.schedule.ProposeSchedule(ctx, id, *args.starts)
		})
	case toolProposeCancel:
		return o.propose(ctx, call.ID, func() (selfschedule.Proposal, error) {
			return o.schedule.ProposeCancel(ctx, id, *args.appointment)
		})
	case toolProposeReschedule:
		return o.propose(ctx, call.ID, func() (selfschedule.Proposal, error) {
			return o.schedule.ProposeReschedule(ctx, id, *args.appointment, *args.starts)
		})
	default:
		return toolErr(call.ID, "not_allowed", "Função não permitida"), nil, readSnap{}, true
	}
}

// readyIDs exige os dois IDs que só Resolve preenche. Um só não basta:
// identidade pela metade não é paciente de clínica nenhuma.
func readyIDs(clinic, patient uuid.UUID) bool {
	return clinic != uuid.Nil && patient != uuid.Nil
}

func (o *Orchestrator) listSlots(ctx context.Context, id selfschedule.Identity, callID string, args callArgs) (ai.ToolResult, *selfschedule.Proposal, readSnap, bool) {
	days := 0
	if args.days != nil {
		days = *args.days
	}
	slots, err := o.schedule.Slots(ctx, id, selfschedule.SlotRequest{
		FromDate: o.fromDate(args.from), Days: days, ForAppointmentID: args.appointment,
	})
	if err != nil {
		code, msg := classify(err)
		o.logger.LogAttrs(ctx, slog.LevelWarn, "assist tool failed", slog.String("tool", toolListSlots), slog.String("code", code))
		return toolErr(callID, code, msg), nil, readSnap{}, true
	}
	return toolOK(callID, encodeSlots(slots)), nil, readSnap{ok: true, text: slotsMessage(slots)}, false
}

func (o *Orchestrator) fromDate(explicit *time.Time) time.Time {
	if explicit != nil {
		return *explicit
	}
	y, m, d := o.now().In(br.SaoPaulo).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (o *Orchestrator) nextAppointment(ctx context.Context, id selfschedule.Identity, callID string) (ai.ToolResult, *selfschedule.Proposal, readSnap, bool) {
	v, err := o.schedule.NextAppointment(ctx, id)
	if errors.Is(err, selfschedule.ErrNoUpcoming) {
		return toolOK(callID, encodeNone()), nil, readSnap{ok: true, text: msgNoUpcoming}, false
	}
	if err != nil {
		code, msg := classify(err)
		o.logger.LogAttrs(ctx, slog.LevelWarn, "assist tool failed", slog.String("tool", toolNextAppointment), slog.String("code", code))
		return toolErr(callID, code, msg), nil, readSnap{}, true
	}
	return toolOK(callID, encodeAppointment(v)), nil, readSnap{ok: true, text: nextMessage(v)}, false
}

func (o *Orchestrator) propose(ctx context.Context, callID string, fn func() (selfschedule.Proposal, error)) (ai.ToolResult, *selfschedule.Proposal, readSnap, bool) {
	p, err := fn()
	if err != nil {
		code, msg := classify(err)
		o.logger.LogAttrs(ctx, slog.LevelWarn, "assist tool failed", slog.String("code", code))
		return toolErr(callID, code, msg), nil, readSnap{}, true
	}
	return toolOK(callID, encodeProposal(p)), &p, readSnap{}, false
}

func (o *Orchestrator) overContext(msgs []ai.Message) bool {
	return contextExhausted(contextSize(o.request(msgs)), o.limits.MaxContextBytes)
}

func (o *Orchestrator) request(msgs []ai.Message) ai.Request {
	cp := make([]ai.Message, len(msgs))
	copy(cp, msgs)
	return ai.Request{System: systemPrompt, Messages: cp, Tools: append([]ai.ToolDefinition(nil), toolDefinitions()...)}
}

func cloneAssistant(resp *ai.Response) ai.Message {
	m := resp.AssistantMessage()
	m.Text = capRunes(m.Text, maxStoredRunes)
	if len(m.ProviderState) > 0 {
		m.ProviderState = append([]byte(nil), m.ProviderState...)
	}
	if len(m.ToolCalls) > 0 {
		m.ToolCalls = append([]ai.ToolCall(nil), m.ToolCalls...)
		for i := range m.ToolCalls {
			if len(m.ToolCalls[i].Arguments) > 0 {
				m.ToolCalls[i].Arguments = append([]byte(nil), m.ToolCalls[i].Arguments...)
			}
		}
	}
	return m
}

func providerCode(err error) string {
	var aerr *ai.Error
	if errors.As(err, &aerr) && aerr.Kind != nil {
		return aerr.Kind.Error()
	}
	return "failed"
}

func contextSize(req ai.Request) int {
	n := len(req.System)
	for _, m := range req.Messages {
		n += len(m.Text) + len(m.ProviderState)
		for _, c := range m.ToolCalls {
			n += len(c.ID) + len(c.Name) + len(c.Arguments)
		}
		for _, res := range m.ToolResults {
			n += len(res.CallID) + len(res.Content)
		}
	}
	for _, t := range req.Tools {
		n += len(t.Name) + len(t.Description) + len(t.Schema)
	}
	return n
}
