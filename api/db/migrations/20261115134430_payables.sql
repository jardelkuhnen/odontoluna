-- +goose Up
-- Contas a pagar da clínica (aluguel, folha, laboratório...). Valores em
-- centavos; datas sem hora. Em aberto enquanto paid_at é nulo. Conta com
-- repetição gera a próxima ao ser paga; previous_id, único, liga a próxima à
-- anterior e impede uma segunda "próxima" quando a baixa é desfeita e refeita.
create table payables (
  id            uuid primary key default gen_random_uuid(),
  clinic_id     uuid not null references clinics (id),
  description   text not null check (btrim(description) <> ''),
  -- fornecedor em texto livre (não há cadastro de fornecedores)
  supplier      text check (supplier is null or btrim(supplier) <> ''),
  category      text not null
    check (category in ('rent', 'payroll', 'taxes', 'materials', 'lab', 'utilities', 'other')),
  amount_cents  bigint not null check (amount_cents > 0),
  due_date      date not null,
  -- forma de pagamento prevista
  method        text
    check (method in ('pix', 'cash', 'debit_card', 'credit_card', 'boleto', 'bank_transfer')),
  recurrence    text not null default 'none'
    check (recurrence in ('none', 'weekly', 'monthly', 'yearly')),
  notes         text check (notes is null or btrim(notes) <> ''),
  -- Anexo (PDF ou imagem) no object storage, na chave
  -- <clinic_id>/payables/<id>. Sem confirmed_at o envio ainda não foi conferido.
  attachment_name         text,
  attachment_content_type text,
  attachment_size_bytes   bigint,
  attachment_confirmed_at timestamptz,
  paid_at       date,
  paid_by       uuid references users (id),
  created_by    uuid not null references users (id),
  previous_id   uuid unique references payables (id),
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now(),
  archived_at   timestamptz,
  check ((paid_at is null) = (paid_by is null)),
  check (
    (attachment_name is null and attachment_content_type is null and attachment_size_bytes is null
      and attachment_confirmed_at is null)
    or (attachment_name is not null and attachment_content_type in ('application/pdf', 'image/jpeg', 'image/png', 'image/heic')
      and attachment_size_bytes > 0)
  )
);

create index payables_clinic_id_due_date_idx on payables (clinic_id, due_date);

-- +goose Down
drop table payables;
