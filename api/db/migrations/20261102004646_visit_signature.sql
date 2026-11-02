-- +goose Up
-- Termo de atendimento assinado pelo paciente ao concluir a consulta: é um
-- documento do paciente (PDF, categoria visit_term) ligado à consulta. O hash é o
-- SHA-256 do conteúdo do termo (texto + assinatura); reopened_at marca o
-- termo cuja consulta foi reaberta (nunca é apagado).
alter table patient_documents drop constraint patient_documents_category_check;
alter table patient_documents add constraint patient_documents_category_check
  check (category in ('clinical', 'administrative', 'visit_term'));

alter table patient_documents
  add column appointment_id  uuid,
  add column content_sha256  text,
  add column reopened_at     timestamptz,
  add constraint patient_documents_appointment_fk
    foreign key (clinic_id, appointment_id) references appointments (clinic_id, id),
  add constraint patient_documents_signed_check
    check ((appointment_id is null) = (content_sha256 is null)
      and (appointment_id is not null or reopened_at is null)
      and (content_sha256 is null or content_sha256 ~ '^[0-9a-f]{64}$'));

-- Um termo vigente por consulta; os de consulta reaberta ficam no histórico.
create unique index patient_documents_active_signature_idx
  on patient_documents (clinic_id, appointment_id)
  where appointment_id is not null and reopened_at is null;

-- appointment_details é `select a.*`: recriada com o termo assinado vigente
-- da consulta (nulo: sem assinatura).
drop view appointment_details;
create view appointment_details as
select a.*, p.full_name as patient_name, u.name as dentist_name, r.name as room_name,
  sd.id as signature_document_id
from appointments a
join patients p on p.id = a.patient_id and p.clinic_id = a.clinic_id
join users u on u.id = a.dentist_id and u.clinic_id = a.clinic_id
join rooms r on r.id = a.room_id and r.clinic_id = a.clinic_id
-- no máximo uma linha por consulta: patient_documents_active_signature_idx
left join patient_documents sd on sd.clinic_id = a.clinic_id and sd.appointment_id = a.id
  and sd.reopened_at is null and sd.archived_at is null;

-- +goose Down
drop view appointment_details;
create view appointment_details as
select a.*, p.full_name as patient_name, u.name as dentist_name, r.name as room_name
from appointments a
join patients p on p.id = a.patient_id and p.clinic_id = a.clinic_id
join users u on u.id = a.dentist_id and u.clinic_id = a.clinic_id
join rooms r on r.id = a.room_id and r.clinic_id = a.clinic_id;

drop index patient_documents_active_signature_idx;
alter table patient_documents
  drop constraint patient_documents_signed_check,
  drop constraint patient_documents_appointment_fk,
  drop column reopened_at,
  drop column content_sha256,
  drop column appointment_id;

delete from patient_documents where category = 'visit_term';
alter table patient_documents drop constraint patient_documents_category_check;
alter table patient_documents add constraint patient_documents_category_check
  check (category in ('clinical', 'administrative'));
