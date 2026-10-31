-- name: ListAppointmentProcedures :many
select id, clinic_id, appointment_id, procedure_id, plan_item_id, quantity::float8 as quantity, created_by, created_at
from appointment_procedures
where clinic_id = @clinic_id and appointment_id = @appointment_id
order by created_at, id;

-- name: InsertAppointmentProcedure :exec
insert into appointment_procedures (clinic_id, appointment_id, procedure_id, plan_item_id, quantity, created_by)
values (@clinic_id, @appointment_id, @procedure_id, @plan_item_id, @quantity::float8, @created_by);

-- name: DeleteManualAppointmentProcedures :exec
-- Apaga só as linhas lançadas à mão; as do plano seguem as sessões.
delete from appointment_procedures
where clinic_id = @clinic_id and appointment_id = @appointment_id and plan_item_id is null;

-- name: DeleteSessionAppointmentProcedure :exec
delete from appointment_procedures
where clinic_id = @clinic_id and appointment_id = @appointment_id and plan_item_id = @plan_item_id;
