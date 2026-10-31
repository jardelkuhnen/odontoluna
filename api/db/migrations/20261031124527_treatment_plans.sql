-- +goose Up
-- Plano de tratamento: itens do catálogo por paciente, preço da manutenção com
-- histórico de reajustes e ligação com o orçamento gerado a partir dele.
-- Valores em centavos; o limite de preço é o do catálogo (R$ 1.000.000,00).
create table treatment_plans (
  id           uuid primary key default gen_random_uuid(),
  clinic_id    uuid not null references clinics (id),
  patient_id   uuid not null references patients (id),
  dentist_id   uuid not null references users (id),
  -- sequencial por clínica, começando em 1
  number       integer not null check (number > 0),
  title        text not null check (btrim(title) <> ''),
  kind         text not null default 'general' check (kind in ('general', 'orthodontics')),
  notes        text,
  status       text not null default 'draft'
    check (status in ('draft', 'pending', 'active', 'completed', 'closed')),
  -- só o plano encerrado tem motivo
  close_reason text check (close_reason in ('refused', 'expired', 'cancelled', 'abandoned')),
  created_at   timestamptz not null default now(),
  updated_at   timestamptz not null default now(),
  check ((status = 'closed') = (close_reason is not null)),
  unique (clinic_id, number),
  -- alvo das FKs compostas: a linha filha é da mesma clínica do plano
  unique (clinic_id, id)
);

create index treatment_plans_clinic_id_patient_id_idx on treatment_plans (clinic_id, patient_id);

create table treatment_plan_items (
  id             uuid primary key default gen_random_uuid(),
  clinic_id      uuid not null references clinics (id),
  plan_id        uuid not null,
  procedure_id   uuid not null references procedures (id),
  -- dentista do item; vazio = o dentista do plano
  dentist_id     uuid references users (id),
  item_type      text not null check (item_type in ('fixed', 'maintenance')),
  description    text not null check (btrim(description) <> ''),
  -- dente na notação FDI (ex.: 16, 48, 75); vazio = sem dente específico
  tooth          text,
  position       integer not null check (position >= 0),
  status         text not null default 'pending' check (status in ('pending', 'done')),
  -- item fixo: sessões previstas e valores (preço do catálogo por sessão)
  sessions       integer check (sessions between 1 and 60),
  unit_price_cents bigint check (unit_price_cents between 0 and 100000000),
  discount_cents bigint check (discount_cents >= 0),
  total_cents    bigint check (total_cents = sessions * unit_price_cents - discount_cents and total_cents >= 0),
  -- manutenção: dias entre visitas; o preço vem de treatment_plan_maintenance_prices
  interval_days  integer check (interval_days between 1 and 365),
  foreign key (clinic_id, plan_id) references treatment_plans (clinic_id, id) on delete cascade,
  unique (clinic_id, id),
  unique (clinic_id, plan_id, position),
  check (
    (item_type = 'fixed' and sessions is not null and unit_price_cents is not null
      and discount_cents is not null and total_cents is not null and interval_days is null)
    or
    (item_type = 'maintenance' and sessions is null and unit_price_cents is null
      and discount_cents is null and total_cents is null and interval_days is not null
      and status = 'pending')
  )
);

-- Histórico de preço da manutenção. O preço de um dia é o da linha de
-- starts_on mais recente até aquele dia; reajuste é sempre linha nova.
create table treatment_plan_maintenance_prices (
  id          uuid primary key default gen_random_uuid(),
  clinic_id   uuid not null references clinics (id),
  item_id     uuid not null,
  price_cents bigint not null check (price_cents between 0 and 100000000),
  starts_on   date not null,
  created_by  uuid references users (id),
  created_at  timestamptz not null default now(),
  foreign key (clinic_id, item_id) references treatment_plan_items (clinic_id, id) on delete cascade,
  unique (clinic_id, item_id, starts_on)
);

-- Orçamento gerado de um plano. Um plano tem no máximo um orçamento em
-- rascunho ou apresentado; o aceito é imutável e novos itens geram outro.
alter table quotes add column plan_id uuid;
alter table quotes add foreign key (clinic_id, plan_id) references treatment_plans (clinic_id, id);
create unique index quotes_open_plan_idx on quotes (clinic_id, plan_id)
  where plan_id is not null and status in ('draft', 'presented');

-- Linha informativa (ex.: manutenção por visita) aparece no orçamento mas não
-- entra no subtotal.
alter table quote_items add column plan_item_id uuid;
alter table quote_items add column informational boolean not null default false;
-- Apagar o item do plano (só em plano em rascunho) solta a linha do orçamento
-- em rascunho, que o plano regenera em seguida.
alter table quote_items add foreign key (clinic_id, plan_item_id)
  references treatment_plan_items (clinic_id, id) on delete set null (plan_item_id);

-- quote_details é `select q.*`: recriada para incluir plan_id.
drop view quote_details;
create view quote_details as
select q.*, p.full_name as patient_name, u.name as dentist_name
from quotes q
join patients p on p.id = q.patient_id and p.clinic_id = q.clinic_id
left join users u on u.id = q.dentist_id and u.clinic_id = q.clinic_id;

-- +goose Down
drop view quote_details;
alter table quote_items drop column informational;
alter table quote_items drop column plan_item_id;
drop index quotes_open_plan_idx;
alter table quotes drop column plan_id;
create view quote_details as
select q.*, p.full_name as patient_name, u.name as dentist_name
from quotes q
join patients p on p.id = q.patient_id and p.clinic_id = q.clinic_id
left join users u on u.id = q.dentist_id and u.clinic_id = q.clinic_id;
drop table treatment_plan_maintenance_prices;
drop table treatment_plan_items;
drop table treatment_plans;
