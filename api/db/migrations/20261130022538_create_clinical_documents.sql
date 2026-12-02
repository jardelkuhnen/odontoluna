-- +goose Up
-- Documentos clínicos emitidos pela clínica (ADR 0015): receituário, atestado
-- e termo de consentimento. Cada um é um registro estruturado aqui mais o PDF
-- gerado, guardado em patient_documents na categoria 'issued': a categoria
-- esconde o PDF da recepção e o torna imutável (nunca é excluído).
alter table patient_documents drop constraint patient_documents_category_check;
alter table patient_documents add constraint patient_documents_category_check
  check (category in ('clinical', 'administrative', 'visit_term', 'issued'));

create table clinical_documents (
  id             uuid primary key default gen_random_uuid(),
  clinic_id      uuid not null references clinics (id),
  patient_id     uuid not null references patients (id),
  -- o PDF no histórico de documentos do paciente
  document_id    uuid not null,
  kind           text not null check (kind in ('prescription', 'certificate', 'consent_term')),
  -- prescription: simple | controlled; certificate: attendance | rest;
  -- consent_term: o modelo do termo. Validado pelo service de cada tipo.
  subtype        text not null check (btrim(subtype) <> ''),
  appointment_id uuid,
  -- Dentista emissor. Nome e CRO são copiados na emissão: o documento
  -- emitido não muda se o cadastro mudar depois.
  dentist_id     uuid not null references users (id),
  dentist_name   text not null check (btrim(dentist_name) <> ''),
  dentist_cro    text not null check (btrim(dentist_cro) <> ''),
  -- Conteúdo específico do tipo (receita: itens e observações).
  content        jsonb not null,
  issued_by      uuid not null references users (id),
  issued_at      timestamptz not null default now(),
  unique (clinic_id, id),
  unique (clinic_id, document_id),
  foreign key (clinic_id, document_id) references patient_documents (clinic_id, id),
  foreign key (clinic_id, appointment_id) references appointments (clinic_id, id)
);

create index clinical_documents_clinic_id_patient_id_idx on clinical_documents (clinic_id, patient_id);

-- +goose Down
drop table clinical_documents;

delete from document_access_logs
  where document_id in (select id from patient_documents where category = 'issued');
delete from patient_documents where category = 'issued';
alter table patient_documents drop constraint patient_documents_category_check;
alter table patient_documents add constraint patient_documents_category_check
  check (category in ('clinical', 'administrative', 'visit_term'));
