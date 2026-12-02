-- name: CreatePatientDocument :one
-- Nasce 'pending'; o service confirma depois de conferir o arquivo.
insert into patient_documents (clinic_id, patient_id, category, name, content_type, size_bytes, uploaded_by)
values (@clinic_id, @patient_id, @category, @name, @content_type, @size_bytes, @uploaded_by)
returning *;

-- name: GetPatientDocument :one
select sqlc.embed(d), u.name as uploaded_by_name, ap.starts_at as appointment_starts_at
from patient_documents d
join users u on u.id = d.uploaded_by and u.clinic_id = d.clinic_id
left join appointments ap on ap.id = d.appointment_id and ap.clinic_id = d.clinic_id
where d.clinic_id = @clinic_id and d.id = @id and d.archived_at is null;

-- name: MarkPatientDocumentAvailable :one
update patient_documents set status = 'available', updated_at = now()
where clinic_id = @clinic_id and id = @id and status = 'pending' and archived_at is null
returning *;

-- name: DeletePendingPatientDocument :exec
-- Envio recusado ou abandonado: nunca foi um documento, então sai da tabela.
delete from patient_documents
where clinic_id = @clinic_id and id = @id and status = 'pending';

-- name: ArchivePatientDocument :execrows
-- Termo assinado (appointment_id) e documento emitido ('issued') são
-- imutáveis: nunca são arquivados.
update patient_documents set archived_at = now(), updated_at = now()
where clinic_id = @clinic_id and id = @id and status = 'available' and archived_at is null
  and appointment_id is null and category <> 'issued';

-- name: ListPatientDocuments :many
-- Só disponíveis. categories limita o que o papel do usuário pode ver.
select sqlc.embed(d), u.name as uploaded_by_name, ap.starts_at as appointment_starts_at
from patient_documents d
join users u on u.id = d.uploaded_by and u.clinic_id = d.clinic_id
left join appointments ap on ap.id = d.appointment_id and ap.clinic_id = d.clinic_id
where d.clinic_id = @clinic_id and d.patient_id = @patient_id
  and d.status = 'available' and d.archived_at is null
  and d.category = any(@categories::text[])
order by d.created_at desc, d.id
limit @page_limit offset @page_offset;

-- name: CountPatientDocuments :one
select count(*) from patient_documents
where clinic_id = @clinic_id and patient_id = @patient_id
  and status = 'available' and archived_at is null
  and category = any(@categories::text[]);

-- name: CreateDocumentAccessLog :exec
insert into document_access_logs (clinic_id, document_id, user_id, action)
values (@clinic_id, @document_id, @user_id, @action);

-- name: ListDocumentAccessLogs :many
select * from document_access_logs
where clinic_id = @clinic_id and document_id = @document_id
order by created_at, id;

-- name: CreateSignedPatientDocument :one
-- Termo assinado na conclusão da consulta: nasce disponível (o arquivo é
-- gerado e gravado pela API, não enviado pelo cliente).
insert into patient_documents (id, clinic_id, patient_id, category, name, content_type, size_bytes, status,
                               uploaded_by, appointment_id, content_sha256)
values (@id, @clinic_id, @patient_id, 'visit_term', @name, 'application/pdf', @size_bytes, 'available',
        @uploaded_by, @appointment_id, @content_sha256)
returning *;

-- name: MarkAppointmentDocumentsReopened :exec
-- Consulta reaberta: o termo vigente vira histórico.
update patient_documents set reopened_at = now(), updated_at = now()
where clinic_id = @clinic_id and appointment_id = @appointment_id and reopened_at is null;

-- name: CreateIssuedPatientDocument :one
-- PDF de documento clínico emitido (receita, atestado, termo): nasce
-- disponível, gerado e gravado pela API.
insert into patient_documents (id, clinic_id, patient_id, category, name, content_type, size_bytes, status, uploaded_by)
values (@id, @clinic_id, @patient_id, 'issued', @name, 'application/pdf', @size_bytes, 'available', @uploaded_by)
returning *;
