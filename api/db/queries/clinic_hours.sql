-- name: ListClinicHours :many
select * from clinic_hours
where clinic_id = @clinic_id
order by weekday, opens_at;

-- name: LockClinicForHours :exec
-- Serializa trocas concorrentes da semana da mesma clínica.
select id from clinics
where id = @clinic_id
for update;

-- name: DeleteClinicHours :exec
delete from clinic_hours
where clinic_id = @clinic_id;

-- name: InsertClinicHours :exec
insert into clinic_hours (clinic_id, weekday, opens_at, closes_at)
select @clinic_id, unnest(@weekdays::smallint[]), unnest(@opens_at::time[]), unnest(@closes_at::time[]);
