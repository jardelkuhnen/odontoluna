-- +goose Up
-- Responsável legal e contato de emergência do paciente (JBK-164).
-- Opcionais no banco; o service exige o responsável para menor de 18 anos.
alter table patients
  add column guardian_name           text,
  add column guardian_cpf            text,
  add column guardian_phone          text,
  add column guardian_relationship   text,
  add column emergency_contact_name  text,
  add column emergency_contact_phone text;

-- Anamnese estruturada: uma por paciente, sobrescrita a cada edição.
create table patient_anamneses (
  id              uuid primary key default gen_random_uuid(),
  clinic_id       uuid not null references clinics (id),
  patient_id      uuid not null,
  allergies       text[] not null default '{}',
  conditions      text[] not null default '{}' check (conditions <@ array[
    'hypertension', 'diabetes', 'heart_disease', 'bleeding_disorder', 'hepatitis', 'hiv',
    'pregnant', 'lactating', 'smoker', 'bisphosphonates', 'anticoagulants', 'pacemaker'
  ]::text[]),
  medications     text not null default '',
  asa_status      text not null default 'I' check (asa_status in ('I', 'II', 'III', 'IV')),
  clinical_alerts text not null default '',
  notes           text not null default '',
  updated_by      uuid not null references users (id),
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  unique (clinic_id, patient_id),
  foreign key (clinic_id, patient_id) references patients (clinic_id, id)
);

-- +goose Down
drop table patient_anamneses;

alter table patients
  drop column guardian_name,
  drop column guardian_cpf,
  drop column guardian_phone,
  drop column guardian_relationship,
  drop column emergency_contact_name,
  drop column emergency_contact_phone;
