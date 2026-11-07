-- +goose Up
-- Autoatendimento de agenda por canal de mensagens (JBK-101): antecedência de
-- cancelamento/remarcação, destino do canal -> clínica e confirmações do paciente.

-- Minutos mínimos entre agora e o início da consulta para o paciente cancelar
-- ou remarcar sozinho. Padrão 120 (2 h); 0 libera até o horário; no máximo 7 dias.
alter table clinics
  add column change_notice_minutes integer not null default 120
    check (change_notice_minutes between 0 and 10080);

-- Destino validado do canal (ex.: id do número de WhatsApp da clínica) -> clínica.
-- A clínica de uma mensagem vem daqui, nunca do texto nem da IA. O destino é
-- único por canal na instalação inteira.
create table channel_destinations (
  id          uuid primary key default gen_random_uuid(),
  clinic_id   uuid not null references clinics (id),
  channel     text not null check (btrim(channel) <> ''),
  destination text not null check (btrim(destination) <> ''),
  active      boolean not null default true,
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now(),
  unique (channel, destination)
);

create index channel_destinations_clinic_id_idx on channel_destinations (clinic_id);

-- Confirmação do paciente: guarda a operação e os parâmetros mostrados a ele.
-- Só vale para o paciente e a clínica que a pediram, uma única vez, até expires_at.
create table self_service_confirmations (
  id             uuid primary key default gen_random_uuid(),
  clinic_id      uuid not null references clinics (id),
  patient_id     uuid not null references patients (id),
  operation      text not null check (operation in ('schedule', 'cancel', 'reschedule')),
  appointment_id uuid references appointments (id),
  dentist_id     uuid references users (id),
  room_id        uuid references rooms (id),
  starts_at      timestamptz,
  ends_at        timestamptz,
  expires_at     timestamptz not null,
  used_at        timestamptz,
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  check (
    (operation = 'schedule' and appointment_id is null
      and dentist_id is not null and room_id is not null and starts_at is not null and ends_at > starts_at)
    or (operation = 'cancel' and appointment_id is not null
      and dentist_id is null and room_id is null and starts_at is null and ends_at is null)
    or (operation = 'reschedule' and appointment_id is not null
      and dentist_id is not null and room_id is not null and starts_at is not null and ends_at > starts_at)
  )
);

create index self_service_confirmations_clinic_id_patient_id_idx
  on self_service_confirmations (clinic_id, patient_id, created_at);

-- Identificação do paciente pelo telefone da mensagem, dentro da clínica.
create index patients_clinic_id_phone_idx on patients (clinic_id, phone) where phone is not null;
create index patients_clinic_id_whatsapp_idx on patients (clinic_id, whatsapp) where whatsapp is not null;

-- +goose Down
drop index patients_clinic_id_whatsapp_idx;
drop index patients_clinic_id_phone_idx;
drop table self_service_confirmations;
drop table channel_destinations;
alter table clinics drop column change_notice_minutes;
