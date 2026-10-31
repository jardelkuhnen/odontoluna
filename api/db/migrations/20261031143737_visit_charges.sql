-- +goose Up
-- Cobrança de uma visita de manutenção: nasce quando a consulta é concluída
-- (uma por sessão de manutenção) e é paga pelo livro de pagamentos. O valor
-- é o preço vigente no dia e fica congelado; reajuste depois não o altera.
create table visit_charges (
  id              uuid primary key default gen_random_uuid(),
  clinic_id       uuid not null references clinics (id),
  patient_id      uuid not null references patients (id),
  plan_id         uuid not null,
  item_id         uuid not null,
  -- some quando a sessão é desfeita (a cobrança já está cancelada nessa hora)
  session_id      uuid,
  appointment_id  uuid not null,
  amount_cents    bigint not null check (amount_cents > 0),
  -- desconto pontual; com 100% a cobrança vira cortesia
  discount_cents  bigint not null default 0 check (discount_cents >= 0),
  discount_reason text,
  discounted_by   uuid references users (id),
  charge_date     date not null,
  status          text not null default 'open' check (status in ('open', 'paid', 'courtesy', 'cancelled')),
  cancelled_at    timestamptz,
  cancel_reason   text,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  check (discount_cents <= amount_cents),
  check ((discount_cents > 0) = (btrim(coalesce(discount_reason, '')) <> '')),
  check ((status = 'cancelled') = (cancelled_at is not null and btrim(coalesce(cancel_reason, '')) <> '')),
  unique (clinic_id, id),
  foreign key (clinic_id, plan_id) references treatment_plans (clinic_id, id),
  foreign key (clinic_id, item_id) references treatment_plan_items (clinic_id, id),
  foreign key (clinic_id, appointment_id) references appointments (clinic_id, id),
  foreign key (clinic_id, session_id) references treatment_plan_sessions (clinic_id, id)
    on delete set null (session_id)
);

-- no máximo uma cobrança ativa por sessão
create unique index visit_charges_active_session_idx on visit_charges (clinic_id, session_id)
  where session_id is not null and status <> 'cancelled';
create index visit_charges_clinic_id_patient_id_idx on visit_charges (clinic_id, patient_id);
create index visit_charges_clinic_id_appointment_id_idx on visit_charges (clinic_id, appointment_id);

-- O pagamento (e o estorno, que herda o alvo) é de um orçamento ou de uma
-- cobrança de visita, nunca dos dois nem de nenhum.
alter table payments alter column quote_id drop not null;
alter table payments add column visit_charge_id uuid;
alter table payments add foreign key (clinic_id, visit_charge_id) references visit_charges (clinic_id, id);
alter table payments add check (num_nonnulls(quote_id, visit_charge_id) = 1);
create index payments_clinic_id_visit_charge_id_idx on payments (clinic_id, visit_charge_id)
  where visit_charge_id is not null;

-- +goose Down
-- Os lançamentos de cobrança não cabem no esquema antigo (quote_id obrigatório).
alter table payments disable trigger payments_no_change;
delete from payments where visit_charge_id is not null and refund_of_id is not null;
delete from payments where visit_charge_id is not null;
alter table payments enable trigger payments_no_change;
drop index payments_clinic_id_visit_charge_id_idx;
alter table payments drop column visit_charge_id;
alter table payments alter column quote_id set not null;
drop table visit_charges;
