-- name: LockPatientOdontogram :one
-- Trava o paciente até o fim da transação: as regras entre marcações do mesmo
-- dente (estado único, dente ausente) não valem com duas edições ao mesmo tempo.
select id from patients
where id = @patient_id and clinic_id = @clinic_id
for update;

-- name: ListOdontogramMarks :many
select * from odontogram_marks
where clinic_id = @clinic_id and patient_id = @patient_id
order by tooth, surface nulls first, kind;

-- name: ListToothOdontogramMarks :many
select * from odontogram_marks
where clinic_id = @clinic_id and patient_id = @patient_id and tooth = @tooth;

-- name: GetOdontogramMark :one
select * from odontogram_marks
where clinic_id = @clinic_id and patient_id = @patient_id and id = @id;

-- name: UpsertOdontogramMark :one
-- Cria a marcação ou troca a situação da existente (mesmo dente, face e tipo).
insert into odontogram_marks (clinic_id, patient_id, tooth, surface, kind, status)
values (@clinic_id, @patient_id, @tooth, @surface, @kind, @status)
on conflict (clinic_id, patient_id, tooth, coalesce(surface, ''), kind) do update set
  status = excluded.status, updated_at = now()
returning *;

-- name: DeleteOdontogramMark :exec
delete from odontogram_marks
where clinic_id = @clinic_id and patient_id = @patient_id and id = @id;

-- name: InsertOdontogramEvent :exec
insert into odontogram_events (
  clinic_id, patient_id, tooth, surface, kind, from_status, to_status, appointment_id, created_by
) values (
  @clinic_id, @patient_id, @tooth, @surface, @kind, @from_status, @to_status, @appointment_id, @created_by
);

-- name: ListToothOdontogramEvents :many
-- Linha do tempo do dente, da mais recente para a mais antiga. Left join em
-- users: o evento continua visível se o autor não for mais da clínica.
select e.id, e.tooth, e.surface, e.kind, e.from_status, e.to_status,
       e.appointment_id, e.created_by, u.name as author_name, e.created_at
from odontogram_events e
left join users u on u.id = e.created_by and u.clinic_id = e.clinic_id
where e.clinic_id = @clinic_id and e.patient_id = @patient_id and e.tooth = @tooth
order by e.created_at desc, e.id
limit @page_limit offset @page_offset;

-- name: CountToothOdontogramEvents :one
select count(*) from odontogram_events
where clinic_id = @clinic_id and patient_id = @patient_id and tooth = @tooth;
