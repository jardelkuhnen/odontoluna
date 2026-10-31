-- Leituras usam a view appointment_details (consulta + nomes); gravações
-- devolvem só o id, e o repository relê pela view.

-- name: CreateAppointment :one
insert into appointments (clinic_id, patient_id, dentist_id, room_id, starts_at, ends_at, reason)
values (@clinic_id, @patient_id, @dentist_id, @room_id, @starts_at, @ends_at, @reason)
returning id;

-- name: CreateMaintenanceAppointment :one
-- Próxima manutenção de um plano (treatment_plan_id e maintenance andam juntos).
insert into appointments (clinic_id, patient_id, dentist_id, room_id, starts_at, ends_at, reason, treatment_plan_id, maintenance)
values (@clinic_id, @patient_id, @dentist_id, @room_id, @starts_at, @ends_at, @reason, @treatment_plan_id, true)
returning id;

-- name: GetAppointment :one
select * from appointment_details
where id = @id and clinic_id = @clinic_id;

-- name: UpdateAppointmentSchedule :execrows
-- Só grava se o status ainda é o lido pelo service (mudança simultânea → 0 linhas).
update appointments set
  dentist_id = @dentist_id, room_id = @room_id, starts_at = @starts_at, ends_at = @ends_at,
  reason = @reason, updated_at = now()
where id = @id and clinic_id = @clinic_id and status = @status;

-- name: SetAppointmentStatus :execrows
-- Só grava se o status ainda é o lido pelo service (mudança simultânea → 0 linhas).
update appointments set
  status = @to_status, status_changed_at = now(), cancellation_reason = @cancellation_reason,
  updated_at = now()
where id = @id and clinic_id = @clinic_id and status = @from_status;

-- name: FindAppointmentConflict :one
-- A consulta que ocupa a sala ou o dentista no período (mesma regra das
-- restrições de exclusão da tabela). exclude_id é a própria consulta na edição.
select * from appointment_details
where clinic_id = @clinic_id
  and status <> 'cancelled'
  and id <> @exclude_id
  and (room_id = @room_id or dentist_id = @dentist_id)
  and starts_at < @ends_at and ends_at > @starts_at
order by starts_at, id
limit 1;

-- name: ListAppointments :many
-- Consultas que se sobrepõem a [from, to), com filtros opcionais.
select * from appointment_details
where clinic_id = @clinic_id
  and starts_at < @to_time and ends_at > @from_time
  and (sqlc.narg(room_id)::uuid is null or room_id = sqlc.narg(room_id))
  and (sqlc.narg(dentist_id)::uuid is null or dentist_id = sqlc.narg(dentist_id))
  and (sqlc.narg(patient_id)::uuid is null or patient_id = sqlc.narg(patient_id))
order by starts_at, id;

-- ListPatientAppointments e CountPatientAppointments têm os mesmos filtros.
-- upcoming: começam a partir de now, mais próximas primeiro; senão as
-- anteriores, mais recentes primeiro.

-- name: ListPatientAppointments :many
select * from appointment_details
where clinic_id = @clinic_id and patient_id = @patient_id
  and (starts_at >= @now) = @upcoming::bool
order by
  case when @upcoming::bool then starts_at end asc,
  case when not @upcoming::bool then starts_at end desc,
  id
limit @page_limit offset @page_offset;

-- name: CountPatientAppointments :one
select count(*) from appointment_details
where clinic_id = @clinic_id and patient_id = @patient_id
  and (starts_at >= @now) = @upcoming::bool;

-- name: OpenPlanMaintenance :one
-- A próxima manutenção do plano: a consulta de manutenção ainda em aberto.
select * from appointment_details
where clinic_id = @clinic_id and treatment_plan_id = @plan_id and maintenance
  and status in ('scheduled', 'confirmed', 'checked_in', 'in_treatment');

-- name: CancelPlanMaintenance :execrows
-- Plano concluído ou encerrado: a manutenção que ainda não começou é cancelada.
update appointments set
  status = 'cancelled', status_changed_at = now(), cancellation_reason = @reason, updated_at = now()
where clinic_id = @clinic_id and treatment_plan_id = @plan_id and maintenance
  and status in ('scheduled', 'confirmed');
