-- +goose Up
-- btree_gist permite "=" em uuid nas restrições de exclusão abaixo.
create extension if not exists btree_gist;

create table appointments (
  id                  uuid primary key default gen_random_uuid(),
  clinic_id           uuid not null references clinics (id),
  patient_id          uuid not null references patients (id),
  dentist_id          uuid not null references users (id),
  room_id             uuid not null references rooms (id),
  starts_at           timestamptz not null,
  ends_at             timestamptz not null,
  status              text not null default 'scheduled' check (status in (
    'scheduled', 'confirmed', 'checked_in', 'in_treatment', 'completed', 'cancelled', 'no_show'
  )),
  status_changed_at   timestamptz not null default now(),
  reason              text,
  cancellation_reason text,
  created_at          timestamptz not null default now(),
  updated_at          timestamptz not null default now(),
  check (ends_at > starts_at),
  -- Conflito de horário: a mesma sala ou o mesmo dentista não têm duas
  -- consultas sobrepostas, ignorando as canceladas. Garantido pelo banco,
  -- inclusive entre gravações simultâneas.
  constraint appointments_room_overlap exclude using gist (
    clinic_id with =, room_id with =, tstzrange(starts_at, ends_at) with &&
  ) where (status <> 'cancelled'),
  constraint appointments_dentist_overlap exclude using gist (
    clinic_id with =, dentist_id with =, tstzrange(starts_at, ends_at) with &&
  ) where (status <> 'cancelled')
);

-- calendário: consultas da clínica por período
create index appointments_clinic_id_starts_at_idx on appointments (clinic_id, starts_at);
-- histórico do paciente
create index appointments_clinic_id_patient_id_idx on appointments (clinic_id, patient_id, starts_at);

-- Consulta com os nomes que a agenda exibe; leituras do domínio usam esta
-- view, gravações usam a tabela.
create view appointment_details as
select a.*, p.full_name as patient_name, u.name as dentist_name, r.name as room_name
from appointments a
join patients p on p.id = a.patient_id and p.clinic_id = a.clinic_id
join users u on u.id = a.dentist_id and u.clinic_id = a.clinic_id
join rooms r on r.id = a.room_id and r.clinic_id = a.clinic_id;

-- +goose Down
drop view appointment_details;
drop table appointments;
drop extension if exists btree_gist;
