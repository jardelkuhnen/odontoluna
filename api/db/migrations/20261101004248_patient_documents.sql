-- +goose Up
-- Metadados dos documentos do paciente. O arquivo fica no object storage
-- privado, na chave <clinic_id>/<patient_id>/<id> (nunca com o nome original).
-- 'pending': URL de envio emitida, arquivo ainda não conferido; só vira
-- 'available' depois que a API valida tamanho e magic bytes.
create table patient_documents (
  id           uuid primary key default gen_random_uuid(),
  clinic_id    uuid not null references clinics (id),
  patient_id   uuid not null references patients (id),
  category     text not null check (category in ('clinical', 'administrative')),
  -- nome original, só para exibição e para o download
  name         text not null check (btrim(name) <> ''),
  content_type text not null check (content_type in ('application/pdf', 'image/jpeg', 'image/png', 'image/heic')),
  size_bytes   bigint not null check (size_bytes > 0),
  status       text not null default 'pending' check (status in ('pending', 'available')),
  uploaded_by  uuid not null references users (id),
  created_at   timestamptz not null default now(),
  updated_at   timestamptz not null default now(),
  archived_at  timestamptz,
  unique (clinic_id, id)
);

create index patient_documents_clinic_id_patient_id_idx on patient_documents (clinic_id, patient_id);

-- Registro de acesso: cada URL de download emitida e cada exclusão. Só
-- aceita inclusão.
create table document_access_logs (
  id          uuid primary key default gen_random_uuid(),
  clinic_id   uuid not null references clinics (id),
  document_id uuid not null,
  user_id     uuid not null references users (id),
  action      text not null check (action in ('download', 'delete')),
  created_at  timestamptz not null default now(),
  foreign key (clinic_id, document_id) references patient_documents (clinic_id, id)
);

create index document_access_logs_clinic_id_document_id_idx on document_access_logs (clinic_id, document_id);

-- +goose Down
drop table document_access_logs;
drop table patient_documents;
