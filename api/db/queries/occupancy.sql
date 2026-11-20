-- name: ListOccupancyHours :many
-- Faixas de funcionamento da clínica (horário local), base da capacidade.
select weekday, opens_at, closes_at from clinic_hours
where clinic_id = @clinic_id
order by weekday, opens_at;

-- name: ListOccupancyRooms :many
-- Salas ativas, na ordem do cadastro.
select id, name from rooms
where clinic_id = @clinic_id and archived_at is null
order by position, lower(name), id;

-- name: ListOccupancyAppointments :many
-- Consultas não canceladas (faltas contam: o horário ficou reservado) que
-- tocam o intervalo [from_ts, to_ts).
select room_id, starts_at, ends_at from appointments
where clinic_id = @clinic_id
  and status <> 'cancelled'
  and starts_at < @to_ts
  and ends_at > @from_ts;
