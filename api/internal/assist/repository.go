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

// ErrSessionConflict: outra gravação da mesma conversa chegou primeiro.
// A mensagem não é aplicada de novo.
var ErrSessionConflict = errors.New("assist: session conflict")

// Repository guarda a sessão. O pool é o mesmo da clínica; cada mensagem
// abre a própria transação e trava só a linha daquela conversa.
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

// WithLocked cria a linha se faltar, trava, entrega a sessão e grava o
// que o callback deixou. Sessão vencida chega vazia: a proposta antiga
// não volta.
func (r *Repository) WithLocked(ctx context.Context, key SessionKey, now time.Time, fn func(*session) error) error {
	if r == nil || r.pool == nil {
		return errors.New("assist: repository is required")
	}
	return database.WithTx(ctx, r.pool, func(q *db.Queries) error {
		var row db.AssistSession
		var err error
		for attempt := 0; attempt < 2; attempt++ {
			if err = q.EnsureAssistSession(ctx, db.EnsureAssistSessionParams{
				ClinicID: key.ClinicID, Channel: key.Channel, Destination: key.Destination,
				Phone: key.Phone, ExpiresAt: sessionExpiry(now, now),
			}); err != nil {
				return err
			}
			row, err = q.LockAssistSession(ctx, db.LockAssistSessionParams{
				ClinicID: key.ClinicID, Channel: key.Channel, Destination: key.Destination, Phone: key.Phone,
			})
			if !errors.Is(err, pgx.ErrNoRows) {
				break
			}
		}
		if err != nil {
			return err
		}
		calls, err := q.ListAssistSessionCalls(ctx, db.ListAssistSessionCallsParams{
			ClinicID: key.ClinicID, SessionID: row.ID,
		})
		if err != nil {
			return err
		}
		sess := sessionFromRow(row, calls, now)
		if err := fn(sess); err != nil {
			return err
		}
		if sess.drop {
			return q.DeleteAssistSession(ctx, db.DeleteAssistSessionParams{ID: sess.id, ClinicID: key.ClinicID})
		}
		return saveSession(ctx, q, key.ClinicID, sess, now)
	})
}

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

func saveSession(ctx context.Context, q *db.Queries, clinicID uuid.UUID, sess *session, now time.Time) error {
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
		ID: sess.id, ClinicID: clinicID, Version: sess.version,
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
