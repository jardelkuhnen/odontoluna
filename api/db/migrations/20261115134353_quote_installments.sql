-- +goose Up
-- Parcelas de um orçamento aceito: o plano de cobrança (quando e quanto). O
-- valor pago de cada parcela não é gravado: sai do livro `payments`, líquido de
-- estorno, quitando as parcelas em ordem de número (docs/adr/0013).
-- A soma das parcelas igual ao total do orçamento é regra do service.
create table quote_installments (
  id            uuid primary key default gen_random_uuid(),
  clinic_id     uuid not null references clinics (id),
  quote_id      uuid not null,
  number        integer not null check (number >= 1),
  due_date      date not null,
  amount_cents  bigint not null check (amount_cents > 0),
  -- forma de pagamento prevista; vazia quando não foi definida
  method        text
    check (method in ('pix', 'cash', 'debit_card', 'credit_card', 'boleto', 'bank_transfer')),
  created_at    timestamptz not null default now(),
  foreign key (clinic_id, quote_id) references quotes (clinic_id, id),
  unique (clinic_id, quote_id, number)
);

-- a lista de contas a receber filtra por vencimento dentro da clínica
create index quote_installments_clinic_id_due_date_idx on quote_installments (clinic_id, due_date);

-- +goose Down
drop table quote_installments;
