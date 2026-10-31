-- +goose Up
-- Livro de pagamentos e estornos de um orçamento aceito. Valores em centavos.
-- Um registro nunca é editado nem apagado (o gatilho abaixo garante); corrigir
-- é lançar um estorno. O estorno aponta para o pagamento que devolve e herda
-- dele a forma de pagamento.
create table payments (
  id            uuid primary key default gen_random_uuid(),
  clinic_id     uuid not null references clinics (id),
  patient_id    uuid not null references patients (id),
  quote_id      uuid not null,
  kind          text not null check (kind in ('payment', 'refund')),
  method        text not null
    check (method in ('pix', 'cash', 'debit_card', 'credit_card', 'boleto', 'bank_transfer')),
  -- parcelas: só no pagamento em cartão de crédito
  installments  integer check (installments between 1 and 24),
  amount_cents  bigint not null check (amount_cents > 0),
  -- data do recebimento (pagamento) ou do estorno; sem hora
  paid_at       date not null,
  refund_of_id  uuid,
  reason        text,
  created_by    uuid not null references users (id),
  created_at    timestamptz not null default now(),
  unique (clinic_id, id),
  foreign key (clinic_id, quote_id) references quotes (clinic_id, id),
  foreign key (clinic_id, refund_of_id) references payments (clinic_id, id),
  check (installments is null or (kind = 'payment' and method = 'credit_card')),
  check (
    (kind = 'payment' and refund_of_id is null and reason is null)
    or (kind = 'refund' and refund_of_id is not null and btrim(coalesce(reason, '')) <> '')
  )
);

create index payments_clinic_id_quote_id_idx on payments (clinic_id, quote_id);
create index payments_clinic_id_patient_id_idx on payments (clinic_id, patient_id);
create index payments_clinic_id_refund_of_id_idx on payments (clinic_id, refund_of_id)
  where refund_of_id is not null;

-- +goose StatementBegin
create function payments_immutable() returns trigger language plpgsql as $$
begin
  raise exception 'payments are append-only' using errcode = 'restrict_violation';
end;
$$;
-- +goose StatementEnd

create trigger payments_no_change before update or delete on payments
  for each row execute function payments_immutable();

-- +goose Down
drop table payments;
drop function payments_immutable();
