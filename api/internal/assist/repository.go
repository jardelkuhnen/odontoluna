package assist

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

// ErrSessionConflict: a reserva da conversa foi tomada por outra execução
// (ou a linha sumiu) antes de gravar. A mensagem não é aplicada de novo e
// nada é gravado (ADR 0010).
var ErrSessionConflict = errors.New("assist: session conflict")

// ErrSessionBusy: outra mensagem da mesma conversa está reservada e o
// prazo desta terminou esperando. Nada foi aplicado; o transporte pode
// reentregar.
var ErrSessionBusy = errors.New("assist: session busy")

// Repository guarda a sessão. O pool é o mesmo da clínica. Nenhuma
// transação nem trava de linha dura mais que uma instrução curta: a
// exclusão entre mensagens da mesma conversa é uma reserva com token e
// prazo na própria linha (ADR 0010).
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

type SessionKey struct {
	ClinicID    uuid.UUID
	Channel     string
	Destination string
	Phone       string
}

// Reservation é a posse de uma conversa por uma execução. Só o dono (o
// token que confere) renova, grava ou libera; quem perdeu a posse recebe
// ErrSessionConflict e não altera nada.
type Reservation struct {
	repo    *Repository
	clinic  uuid.UUID
	id      uuid.UUID
	token   uuid.UUID
	version int64
	closed  bool
}

// Reserve cria a linha se faltar e a reserva por ttl, se estiver livre ou
// vencida, numa instrução curta e sem transação. Linha reservada por outro
// dono ainda válido: ErrSessionBusy. Sessão vencida chega vazia: a proposta
// antiga não volta.
func (r *Repository) Reserve(ctx context.Context, key SessionKey, now time.Time, ttl time.Duration) (*Reservation, *session, error) {
	if r == nil || r.pool == nil {
		return nil, nil, errors.New("assist: repository is required")
	}
	q := db.New(r.pool)
	if err := q.EnsureAssistSession(ctx, db.EnsureAssistSessionParams{
		ClinicID: key.ClinicID, Channel: key.Channel, Destination: key.Destination,
		Phone: key.Phone, ExpiresAt: sessionExpiry(now, now),
	}); err != nil {
		return nil, nil, err
	}
	token := uuid.New()
	row, err := q.ReserveAssistSession(ctx, db.ReserveAssistSessionParams{
		Token: &token, Until: ptr(now.Add(ttl)), Now: ptr(now),
		ClinicID: key.ClinicID, Channel: key.Channel, Destination: key.Destination, Phone: key.Phone,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrSessionBusy
	}
	if err != nil {
		return nil, nil, err
	}
	calls, err := q.ListAssistSessionCalls(ctx, db.ListAssistSessionCallsParams{
		ClinicID: key.ClinicID, SessionID: row.ID,
	})
	if err != nil {
		// A reserva já foi gravada: devolve a linha em vez de esperar o prazo.
		_ = (&Reservation{repo: r, clinic: key.ClinicID, id: row.ID, token: token}).Release(context.WithoutCancel(ctx))
		return nil, nil, err
	}
	rv := &Reservation{repo: r, clinic: key.ClinicID, id: row.ID, token: token, version: row.Version}
	return rv, sessionFromRow(row, calls, now), nil
}

// Renew confere que a reserva ainda é deste dono e estende o prazo. Zero
// linhas: outra execução tomou a conversa (ou a retenção a apagou).
func (rv *Reservation) Renew(ctx context.Context, now time.Time, ttl time.Duration) error {
	n, err := db.New(rv.repo.pool).RenewAssistSession(ctx, db.RenewAssistSessionParams{
		Until: ptr(now.Add(ttl)), ID: rv.id, ClinicID: rv.clinic, Token: &rv.token,
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrSessionConflict
	}
	return nil
}

// Commit grava a sessão e libera a reserva numa transação curta (sem
// nenhuma espera externa). Resultado de quem perdeu a reserva é descartado.
func (rv *Reservation) Commit(ctx context.Context, sess *session, now time.Time) error {
	err := database.WithTx(ctx, rv.repo.pool, func(q *db.Queries) error {
		if sess.drop {
			n, err := q.DeleteAssistSession(ctx, db.DeleteAssistSessionParams{ID: rv.id, ClinicID: rv.clinic, Token: &rv.token})
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrSessionConflict
			}
			return nil
		}
		sess.version = rv.version
		return saveSession(ctx, q, rv.clinic, rv.token, sess, now)
	})
	if err == nil {
		rv.closed = true
	}
	return err
}

// Release devolve a linha sem alterar o estado (erro, pânico ou abandono).
// Depois de Commit não faz nada. Se falhar, a reserva vence sozinha.
func (rv *Reservation) Release(ctx context.Context) error {
	if rv.closed {
		return nil
	}
	rv.closed = true
	_, err := db.New(rv.repo.pool).ReleaseAssistSession(ctx, db.ReleaseAssistSessionParams{
		ID: rv.id, ClinicID: rv.clinic, Token: &rv.token,
	})
	return err
}

func ptr[T any](v T) *T { return &v }

// DeleteExpired apaga sessões vencidas de todas as clínicas. Não lê o
// conteúdo. O relógio é o do chamador.
func (r *Repository) DeleteExpired(ctx context.Context, now time.Time) error {
	if r == nil || r.pool == nil {
		return errors.New("assist: repository is required")
	}
	return db.New(r.pool).DeleteExpiredAssistSessions(ctx, db.DeleteExpiredAssistSessionsParams{
		Now: now, CreatedBefore: now.Add(-sessionMaxLifetime),
	})
}

func sessionFromRow(row db.AssistSession, calls []db.ListAssistSessionCallsRow, now time.Time) *session {
	if !sessionAlive(now, row.CreatedAt, row.ExpiresAt) {
		return &session{id: row.ID, clinicID: row.ClinicID, version: row.Version, createdAt: now}
	}
	sess := &session{
		id: row.ID, clinicID: row.ClinicID, version: row.Version, createdAt: row.CreatedAt,
		awaitingName: row.AwaitingName, nameHint: row.NameHint,
		lastFingerprint: row.LastMessageSha256, lastReply: row.LastReply,
		lastOutcome: Outcome(row.LastOutcome),
		results:     rememberedCalls(calls),
	}
	if row.PendingConfirmationID != nil && row.PendingExpiresAt != nil {
		p := &selfschedule.Proposal{
			ConfirmationID: *row.PendingConfirmationID,
			ExpiresAt:      *row.PendingExpiresAt,
			Summary:        row.PendingSummary,
		}
		if row.PendingOperation != nil {
			p.Operation = selfschedule.Operation(*row.PendingOperation)
		}
		if row.PendingStartsAt != nil {
			p.StartsAt = *row.PendingStartsAt
		}
		if row.PendingAppointmentID != nil && *row.PendingAppointmentID != uuid.Nil {
			p.Appointment = &selfschedule.AppointmentView{ID: *row.PendingAppointmentID}
		}
		sess.pending = p
	}
	return sess
}

func rememberedCalls(calls []db.ListAssistSessionCallsRow) map[string]ai.ToolResult {
	out := make(map[string]ai.ToolResult, len(calls))
	for _, c := range calls {
		if !callIDAllowed(c.CallID) {
			continue
		}
		out[c.CallID] = rememberedResult(c.CallID, c.IsError)
	}
	return out
}

func saveSession(ctx context.Context, q *db.Queries, clinicID, token uuid.UUID, sess *session, now time.Time) error {
	pending := durableProposal(sess.pending)
	name := capRunes(sess.nameHint, maxNameHintRunes)
	reply := capRunes(sess.lastReply, maxReplyRunes)
	var (
		confirmID *uuid.UUID
		expires   *time.Time
		operation *string
		starts    *time.Time
		apptID    *uuid.UUID
		summary   string
	)
	if pending != nil {
		id := pending.ConfirmationID
		exp := pending.ExpiresAt
		op := string(pending.Operation)
		confirmID, expires, operation = &id, &exp, &op
		if !pending.StartsAt.IsZero() {
			st := pending.StartsAt
			starts = &st
		}
		if pending.Appointment != nil && pending.Appointment.ID != uuid.Nil {
			id := pending.Appointment.ID
			apptID = &id
		}
		summary = pending.Summary
	}
	n, err := q.UpdateAssistSession(ctx, db.UpdateAssistSessionParams{
		AwaitingName: sess.awaitingName, NameHint: name,
		PendingConfirmationID: confirmID, PendingExpiresAt: expires, PendingOperation: operation,
		PendingStartsAt: starts, PendingAppointmentID: apptID, PendingSummary: summary,
		LastMessageSha256: sess.lastFingerprint, LastReply: reply, LastOutcome: string(storedOutcome(sess.lastOutcome)),
		CreatedAt: sess.createdAt, ExpiresAt: sessionExpiry(now, sess.createdAt),
		ID: sess.id, ClinicID: clinicID, Version: sess.version, Token: &token,
	})
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrSessionConflict
	}
	if err := q.DeleteAssistSessionCalls(ctx, db.DeleteAssistSessionCallsParams{
		ClinicID: clinicID, SessionID: sess.id,
	}); err != nil {
		return err
	}
	ids := make([]string, 0, len(sess.results))
	for id := range sess.results {
		if callIDAllowed(id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if len(ids) > maxRememberedCalls {
		return errors.New("assist: too many remembered calls")
	}
	for i, id := range ids {
		if err := q.InsertAssistSessionCall(ctx, db.InsertAssistSessionCallParams{
			SessionID: sess.id, ClinicID: clinicID, CallID: id,
			IsError: sess.results[id].IsError, Position: int32(i),
		}); err != nil {
			return err
		}
	}
	return nil
}
