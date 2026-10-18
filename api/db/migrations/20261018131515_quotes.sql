-- +goose Up
-- Valores em centavos. Os limites de quantidade e de preço são os do DTO e do
-- catálogo (procedures.price_cents até R$ 1.000.000,00).
create table quotes (
  id               uuid primary key default gen_random_uuid(),
  clinic_id        uuid not null references clinics (id),
  patient_id       uuid not null references patients (id),
  dentist_id       uuid not null references users (id),
  -- sequencial por clínica, começando em 1
  number           integer not null check (number > 0),
  status           text not null default 'draft'
    check (status in ('draft', 'presented', 'accepted', 'rejected')),
  subtotal_cents   bigint not null check (subtotal_cents >= 0),
  discount_cents   bigint not null check (discount_cents >= 0),
  total_cents      bigint not null check (total_cents = subtotal_cents - discount_cents and total_cents >= 0),
  valid_until      date,
  notes            text,
  presented_at     timestamptz,
  decided_at       timestamptz,
  rejection_reason text,
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  unique (clinic_id, number),
  -- alvo da FK composta de quote_items: o item é da mesma clínica do orçamento
  unique (clinic_id, id)
);

create index quotes_clinic_id_patient_id_idx on quotes (clinic_id, patient_id);

create table quote_items (
  id               uuid primary key default gen_random_uuid(),
  clinic_id        uuid not null references clinics (id),
  quote_id         uuid not null,
  procedure_id     uuid not null references procedures (id),
  description      text not null check (btrim(description) <> ''),
  -- dente na notação FDI (ex.: 16, 48, 75); vazio = sem dente específico
  tooth            text,
  quantity         integer not null check (quantity between 1 and 999),
  unit_price_cents bigint not null check (unit_price_cents between 0 and 100000000),
  discount_cents   bigint not null check (discount_cents >= 0),
  total_cents      bigint not null check (total_cents = quantity * unit_price_cents - discount_cents and total_cents >= 0),
  position         integer not null check (position >= 0),
  foreign key (clinic_id, quote_id) references quotes (clinic_id, id) on delete cascade,
  unique (clinic_id, quote_id, position)
);

-- Orçamento com os nomes que a lista exibe; leituras usam esta view,
-- gravações usam a tabela. Left join em users: o orçamento continua visível
-- se o dentista deixar a clínica.
create view quote_details as
select q.*, p.full_name as patient_name, u.name as dentist_name
from quotes q
join patients p on p.id = q.patient_id and p.clinic_id = q.clinic_id
left join users u on u.id = q.dentist_id and u.clinic_id = q.clinic_id;

-- +goose Down
drop view quote_details;
drop table quote_items;
drop table quotes;
