-- +goose Up
create table rooms (
  id          uuid primary key default gen_random_uuid(),
  clinic_id   uuid not null references clinics (id),
  name        text not null check (btrim(name) <> ''),
  color       text not null check (color ~ '^#[0-9a-f]{6}$'),
  position    integer not null default 0 check (position >= 0),
  archived_at timestamptz,
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now()
);

create index rooms_clinic_id_position_idx on rooms (clinic_id, position);
-- nome único por clínica entre as salas ativas, sem diferenciar maiúsculas
create unique index rooms_clinic_id_name_key on rooms (clinic_id, lower(name)) where archived_at is null;

-- +goose Down
drop table rooms;
