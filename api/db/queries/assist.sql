-- name: EnsureAssistSession :exec
insert into assist_sessions (clinic_id, channel, destination, phone, expires_at)
values (@clinic_id, @channel, @destination, @phone, @expires_at)
on conflict (clinic_id, channel, destination, phone) do nothing;

-- name: LockAssistSession :one
select id, clinic_id, channel, destination, phone, awaiting_name, name_hint,
  pending_confirmation_id, pending_expires_at, pending_operation, pending_starts_at,
  pending_appointment_id, pending_summary, last_message_sha256, last_reply, last_outcome,
  created_at, updated_at, expires_at, version
from assist_sessions
where clinic_id = @clinic_id and channel = @channel and destination = @destination and phone = @phone
for update;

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
  updated_at = now(),
  version = version + 1
where id = @id and clinic_id = @clinic_id and version = @version;

-- name: DeleteAssistSession :exec
delete from assist_sessions
where id = @id and clinic_id = @clinic_id;

-- name: DeleteExpiredAssistSessions :exec
-- tenancy: exempt varredura de retenção apaga só sessão já vencida, em qualquer clínica
delete from assist_sessions
where expires_at <= @now or created_at <= @created_before;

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
