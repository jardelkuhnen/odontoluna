-- Leituras usam a view visit_note_details (nota + consulta + autor); a
-- gravação não devolve nada, e o repository relê pela view.

-- name: UpsertVisitNote :exec
-- Cria a nota da consulta ou substitui o texto e o autor da existente.
insert into visit_notes (clinic_id, appointment_id, author_id, body)
values (@clinic_id, @appointment_id, @author_id, @body)
on conflict (clinic_id, appointment_id) do update set
  author_id = excluded.author_id, body = excluded.body, updated_at = now();

-- name: GetVisitNote :one
select * from visit_note_details
where clinic_id = @clinic_id and appointment_id = @appointment_id;

-- name: ListPatientVisitNotes :many
-- Notas das consultas do paciente, da consulta mais recente para a mais antiga.
select * from visit_note_details
where clinic_id = @clinic_id and patient_id = @patient_id
order by appointment_starts_at desc, id
limit @page_limit offset @page_offset;

-- name: CountPatientVisitNotes :one
select count(*) from visit_note_details
where clinic_id = @clinic_id and patient_id = @patient_id;
