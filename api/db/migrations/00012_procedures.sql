-- +goose Up
create table procedure_categories (
  id          uuid primary key default gen_random_uuid(),
  clinic_id   uuid not null references clinics (id),
  name        text not null check (btrim(name) <> ''),
  position    integer not null default 0 check (position >= 0),
  archived_at timestamptz,
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now(),
  -- alvo da FK composta de procedures: a categoria é da mesma clínica
  unique (clinic_id, id)
);

create index procedure_categories_clinic_id_position_idx on procedure_categories (clinic_id, position);
-- nome único por clínica entre as categorias ativas, sem diferenciar maiúsculas
create unique index procedure_categories_clinic_id_name_key
  on procedure_categories (clinic_id, lower(name)) where archived_at is null;

-- limites de preço (até R$ 1.000.000,00) e duração iguais aos do DTO
create table procedures (
  id               uuid primary key default gen_random_uuid(),
  clinic_id        uuid not null references clinics (id),
  category_id      uuid not null,
  code             text check (btrim(code) <> ''),
  name             text not null check (btrim(name) <> ''),
  description      text,
  price_cents      bigint not null check (price_cents between 0 and 100000000),
  duration_minutes integer not null check (duration_minutes between 5 and 480),
  archived_at      timestamptz,
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  foreign key (clinic_id, category_id) references procedure_categories (clinic_id, id)
);

create index procedures_clinic_id_category_id_idx on procedures (clinic_id, category_id);
-- código único por clínica entre os procedimentos ativos
create unique index procedures_clinic_id_code_key
  on procedures (clinic_id, lower(code)) where archived_at is null and code is not null;
create index procedures_name_trgm_idx
  on procedures using gin (immutable_unaccent(lower(name)) gin_trgm_ops);

-- +goose Down
drop table procedures;
drop table procedure_categories;
