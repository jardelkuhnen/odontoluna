-- +goose Up
create extension if not exists unaccent;
create extension if not exists pg_trgm;

-- unaccent() é STABLE e não entra em índice; com o dicionário fixo o
-- resultado não muda, então a versão IMMUTABLE é segura.
create function immutable_unaccent(text) returns text
  language sql immutable parallel safe strict
  as $$ select public.unaccent('public.unaccent'::regdictionary, $1) $$;

create table patients (
  id          uuid primary key default gen_random_uuid(),
  clinic_id   uuid not null references clinics (id),
  full_name   text not null check (btrim(full_name) <> ''),
  social_name text,
  cpf         text check (cpf ~ '^[0-9]{11}$'),
  birth_date  date,
  sex         text check (sex in ('female', 'male', 'other')),
  phone       text check (phone ~ '^55[0-9]{10,11}$'),
  whatsapp    text check (whatsapp ~ '^55[0-9]{10,11}$'),
  email       text,
  zip_code    text check (zip_code ~ '^[0-9]{8}$'),
  street      text,
  number      text,
  complement  text,
  district    text,
  city        text,
  state       text check (state ~ '^[A-Z]{2}$'),
  notes       text,
  archived_at timestamptz,
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now()
);

-- listagem por clínica em ordem de nome
create index patients_clinic_id_full_name_idx on patients (clinic_id, full_name);
-- CPF único por clínica quando preenchido (paciente arquivado continua contando)
create unique index patients_clinic_id_cpf_key on patients (clinic_id, cpf) where cpf is not null;
-- busca por nome sem acento (like '%...%')
create index patients_full_name_search_idx on patients
  using gin (immutable_unaccent(lower(full_name)) gin_trgm_ops);

-- +goose Down
drop table patients;
drop function immutable_unaccent(text);
drop extension if exists pg_trgm;
drop extension if exists unaccent;
