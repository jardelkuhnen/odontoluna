-- +goose Up
-- Clínica é o próprio tenant; campos além de nome e documento são
-- preenchidos depois do cadastro (T-12), por isso aceitam null.
create table clinics (
  id              uuid primary key default gen_random_uuid(),
  legal_name      text,
  trade_name      text not null,
  document_type   text not null check (document_type in ('cnpj', 'cpf')),
  document        text not null,
  cro_responsible text,
  email           text,
  phone           text,
  zip_code        text check (zip_code ~ '^[0-9]{8}$'),
  street          text,
  number          text,
  complement      text,
  district        text,
  city            text,
  state           text check (state ~ '^[A-Z]{2}$'),
  timezone        text not null default 'America/Sao_Paulo',
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  -- documento só com dígitos, no tamanho do tipo (AGENTS.md §8)
  constraint clinics_document_check check (
    (document_type = 'cpf' and document ~ '^[0-9]{11}$')
    or (document_type = 'cnpj' and document ~ '^[0-9]{14}$')
  )
);

create table users (
  id                uuid primary key default gen_random_uuid(),
  clinic_id         uuid not null references clinics (id),
  name              text not null,
  email             text not null check (email = lower(email)),
  password_hash     text not null,
  role              text not null check (role in ('admin', 'dentist', 'reception')),
  cro               text,
  email_verified_at timestamptz,
  active            boolean not null default true,
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now()
);

-- e-mail único na instalação inteira: o login acontece antes de saber a clínica
create unique index users_email_key on users (email);
create index users_clinic_id_idx on users (clinic_id);

-- tenancy: exempt pertence ao usuário (users.clinic_id) e é buscado pelo hash antes de haver access token
create table refresh_tokens (
  id         uuid primary key default gen_random_uuid(),
  user_id    uuid not null references users (id),
  token_hash text not null,
  expires_at timestamptz not null,
  revoked_at timestamptz,
  created_at timestamptz not null default now()
);

create unique index refresh_tokens_token_hash_key on refresh_tokens (token_hash);
create index refresh_tokens_user_id_idx on refresh_tokens (user_id);

-- +goose Down
drop table refresh_tokens;
drop table users;
drop table clinics;
