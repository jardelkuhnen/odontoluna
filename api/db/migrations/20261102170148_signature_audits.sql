-- +goose Up
-- Trilha de auditoria do termo de atendimento assinado (JBK-98): quem
-- assinou, de onde e com qual texto, para servir de prova (LGPD, disputa
-- judicial). Uma linha por termo, só inclusão (trigger abaixo). Só admin lê.
create table signature_audits (
  id              uuid primary key default gen_random_uuid(),
  clinic_id       uuid not null references clinics (id),
  document_id     uuid not null,
  appointment_id  uuid not null,
  -- Instante do servidor (nunca o do navegador); o PDF o mostra no fuso da clínica.
  signed_at       timestamptz not null,
  -- Usuário logado que conduziu a assinatura, e o jti do access token usado.
  user_id         uuid not null references users (id),
  user_name       text not null,
  user_role       text not null check (user_role in ('admin', 'dentist', 'reception')),
  session_id      text not null,
  -- Origem da requisição; client_port é nulo quando o proxy não informa a porta.
  client_ip       inet not null,
  client_port     integer check (client_port between 1 and 65535),
  user_agent      text not null,
  signature_sha256 text not null check (signature_sha256 ~ '^[0-9a-f]{64}$'),
  term_version    text not null,
  consent_text    text not null,
  consent_at      timestamptz not null,
  -- SHA-256 do PDF final (com o rodapé); fica aqui porque dentro do PDF mudaria o arquivo.
  pdf_sha256      text not null check (pdf_sha256 ~ '^[0-9a-f]{64}$'),
  created_at      timestamptz not null default now(),
  unique (clinic_id, document_id),
  foreign key (clinic_id, document_id) references patient_documents (clinic_id, id),
  foreign key (clinic_id, appointment_id) references appointments (clinic_id, id)
);

create index signature_audits_clinic_id_appointment_id_idx on signature_audits (clinic_id, appointment_id);

-- +goose StatementBegin
create function signature_audits_append_only() returns trigger language plpgsql as $$
begin
  raise exception 'signature_audits is append-only (% blocked)', tg_op using errcode = '42501';
end;
$$;
-- +goose StatementEnd

create trigger signature_audits_no_change
  before update or delete on signature_audits
  for each row execute function signature_audits_append_only();
create trigger signature_audits_no_truncate
  before truncate on signature_audits
  for each statement execute function signature_audits_append_only();

-- Termos assinados antes desta trilha ficam como estão, marcados como versão
-- sem auditoria (sem backfill).
alter table patient_documents add column without_audit boolean not null default false;
update patient_documents set without_audit = true where category = 'visit_term';

-- +goose Down
alter table patient_documents drop column without_audit;
drop table signature_audits;
drop function signature_audits_append_only();
