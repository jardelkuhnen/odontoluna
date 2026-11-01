-- +goose Up
-- Odontograma do paciente: odontogram_marks é o estado atual (o que o mapa
-- mostra) e odontogram_events é o histórico, só de inclusão.

-- Alvo das FKs compostas: marcação e evento são da mesma clínica do
-- paciente, garantido pelo banco.
alter table patients add constraint patients_clinic_id_id_key unique (clinic_id, id);

create table odontogram_marks (
  id         uuid primary key default gen_random_uuid(),
  clinic_id  uuid not null references clinics (id),
  patient_id uuid not null,
  -- Numeração FDI: permanentes 11–48 (dentes 1–8) e decíduos 51–85 (1–5).
  tooth      smallint not null check (
    (tooth / 10 between 1 and 4 and tooth % 10 between 1 and 8)
    or (tooth / 10 between 5 and 8 and tooth % 10 between 1 and 5)
  ),
  -- null: marcação do dente inteiro.
  surface    text check (surface in ('mesial', 'distal', 'occlusal', 'buccal', 'lingual')),
  kind       text not null check (kind in (
    'cavity', 'restoration', 'sealant',
    'absent', 'implant', 'crown', 'extraction_indicated',
    'bracket', 'band'
  )),
  status     text not null check (status in ('existing', 'planned')),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  foreign key (clinic_id, patient_id) references patients (clinic_id, id),
  -- Marcação de face é só de cárie, restauração e selante, e estes sempre
  -- têm face.
  check ((kind in ('cavity', 'restoration', 'sealant')) = (surface is not null))
);

create unique index odontogram_marks_key
  on odontogram_marks (clinic_id, patient_id, tooth, coalesce(surface, ''), kind);

create table odontogram_events (
  id             uuid primary key default gen_random_uuid(),
  clinic_id      uuid not null references clinics (id),
  patient_id     uuid not null,
  tooth          smallint not null,
  surface        text,
  kind           text not null,
  -- Situação antes e depois; null é "sem a marcação".
  from_status    text check (from_status in ('existing', 'planned')),
  to_status      text check (to_status in ('existing', 'planned')),
  appointment_id uuid,
  created_by     uuid not null references users (id),
  created_at     timestamptz not null default now(),
  check (from_status is distinct from to_status),
  foreign key (clinic_id, patient_id) references patients (clinic_id, id),
  foreign key (clinic_id, appointment_id) references appointments (clinic_id, id)
);

create index odontogram_events_tooth
  on odontogram_events (clinic_id, patient_id, tooth, created_at desc);

-- +goose Down
drop table odontogram_events;
drop table odontogram_marks;
alter table patients drop constraint patients_clinic_id_id_key;
