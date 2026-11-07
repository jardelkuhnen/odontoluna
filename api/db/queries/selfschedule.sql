-- name: GetChangeNotice :one
select change_notice_minutes from clinics
where id = @clinic_id;

-- name: SetChangeNotice :one
update clinics set change_notice_minutes = @change_notice_minutes, updated_at = now()
where id = @clinic_id
returning change_notice_minutes;

-- name: ResolveChannelDestination :one
-- tenancy: exempt a clínica da mensagem é descoberta por este destino, antes de haver clínica
select clinic_id from channel_destinations
where channel = @channel and destination = @destination and active;

-- name: BindChannelDestination :one
insert into channel_destinations (clinic_id, channel, destination)
values (@clinic_id, @channel, @destination)
returning id;

-- name: CreateConfirmation :one
insert into self_service_confirmations (
  clinic_id, patient_id, operation, appointment_id, dentist_id, room_id, starts_at, ends_at, expires_at
) values (
  @clinic_id, @patient_id, @operation, @appointment_id, @dentist_id, @room_id, @starts_at, @ends_at, @expires_at
)
returning *;

-- name: GetConfirmation :one
select * from self_service_confirmations
where id = @id and clinic_id = @clinic_id and patient_id = @patient_id;

-- name: ClaimConfirmation :one
-- Atômico: de duas chamadas simultâneas só uma recebe a linha. Vale até
-- expires_at (exclusive); now vem do service, não do relógio do banco.
update self_service_confirmations set used_at = @now, updated_at = now()
where id = @id and clinic_id = @clinic_id and patient_id = @patient_id
  and used_at is null and expires_at > @now
returning *;
