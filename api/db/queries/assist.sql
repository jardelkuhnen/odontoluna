-- name: EnsureAssistSession :exec
insert into assist_sessions (clinic_id, channel, destination, phone, expires_at)
values (@clinic_id, @channel, @destination, @phone, @expires_at)
on conflict (clinic_id, channel, destination, phone) do nothing;

-- name: ReserveAssistSession :one
-- Reserva curta (ADR 0010): só pega a linha se ninguém a reserva ou se a
-- reserva anterior venceu. Uma instrução, sem for update.
update assist_sessions set
  processing_token = @token,
  processing_until = @until,
  version = version + 1
where clinic_id = @clinic_id and channel = @channel and destination = @destination and phone = @phone
  and (processing_token is null or processing_until <= @now)
returning *;

-- name: RenewAssistSession :execrows
-- Confere que a reserva ainda é do token e estende o prazo.
update assist_sessions set processing_until = @until
where id = @id and clinic_id = @clinic_id and processing_token = @token;

-- name: ReleaseAssistSession :execrows
update assist_sessions set processing_token = null, processing_until = null
where id = @id and clinic_id = @clinic_id and processing_token = @token;

-- name: UpdateAssistSession :execrows
update assist_sessions set
  awaiting_name = @awaiting_name,
  name_hint = @name_hint,
  pending_confirmation_id = @pending_confirmation_id,
  pending_expires_at = @pending_expires_at,
  pending_operation = @pending_operation,
  pending_starts_at = @pending_starts_at,
  pending_appointment_id = @pending_appointment_id,
  pending_summary = @pending_summary,
  last_message_sha256 = @last_message_sha256,
  last_reply = @last_reply,
  last_outcome = @last_outcome,
  created_at = @created_at,
  expires_at = @expires_at,
  processing_token = null,
  processing_until = null,
  updated_at = now(),
  version = version + 1
where id = @id and clinic_id = @clinic_id and version = @version and processing_token = @token;

-- name: DeleteAssistSession :execrows
delete from assist_sessions
where id = @id and clinic_id = @clinic_id and processing_token = @token;

-- name: DeleteExpiredAssistSessions :exec
-- tenancy: exempt varredura de retenção apaga só sessão já vencida, em qualquer clínica
delete from assist_sessions
where (expires_at <= @now or created_at <= @created_before)
  and (processing_token is null or processing_until <= @now);

-- name: ListAssistSessionCalls :many
select call_id, is_error, position
from assist_session_calls
where clinic_id = @clinic_id and session_id = @session_id
order by position;

-- name: DeleteAssistSessionCalls :exec
delete from assist_session_calls
where clinic_id = @clinic_id and session_id = @session_id;

-- name: InsertAssistSessionCall :exec
insert into assist_session_calls (session_id, clinic_id, call_id, is_error, position)
values (@session_id, @clinic_id, @call_id, @is_error, @position);
