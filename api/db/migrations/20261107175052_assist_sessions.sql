-- +goose Up
-- Ciclo de vida da conversa de autoatendimento (JBK-105).
-- Só estado do servidor: chave da clínica/canal/telefone, dica de nome,
-- ponteiro da proposta, ids de chamada já executados e a última resposta
-- para não repetir efeito. Sem texto do paciente, sem texto do modelo,
-- sem ProviderState e sem dado clínico.

create table assist_sessions (
  id                      uuid primary key default gen_random_uuid(),
  clinic_id               uuid not null references clinics (id),
  channel                 text not null check (btrim(channel) <> ''),
  destination             text not null check (btrim(destination) <> ''),
  phone                   text not null check (btrim(phone) <> ''),
  awaiting_name           boolean not null default false,
  name_hint               text not null default '' check (char_length(name_hint) <= 80),
  pending_confirmation_id uuid,
  pending_expires_at      timestamptz,
  pending_operation       text,
  pending_starts_at       timestamptz,
  pending_appointment_id  uuid,
  pending_summary         text not null default '' check (char_length(pending_summary) <= 500),
  last_message_sha256     text not null default '' check (last_message_sha256 = '' or last_message_sha256 ~ '^[0-9a-f]{64}$'),
  last_reply              text not null default '' check (char_length(last_reply) <= 2000),
  last_outcome            text not null default '' check (last_outcome in ('', 'reply', 'handoff')),
  created_at              timestamptz not null default now(),
  updated_at              timestamptz not null default now(),
  expires_at              timestamptz not null,
  version                 bigint not null default 1 check (version > 0),
  unique (clinic_id, channel, destination, phone),
  check (
    pending_confirmation_id is null
    or (
      pending_expires_at is not null
      and pending_operation in ('schedule', 'cancel', 'reschedule')
    )
  )
);

create index assist_sessions_clinic_id_idx on assist_sessions (clinic_id);
create index assist_sessions_expires_at_idx on assist_sessions (expires_at);

-- Ids de chamada já executados nesta sessão. Sem argumentos e sem resultado:
-- recarregar a sessão não repete a ação.
create table assist_session_calls (
  session_id uuid not null references assist_sessions (id) on delete cascade,
  clinic_id  uuid not null references clinics (id),
  call_id    text not null check (char_length(call_id) between 1 and 128),
  is_error   boolean not null,
  position   integer not null check (position >= 0 and position < 32),
  primary key (session_id, call_id)
);

create index assist_session_calls_clinic_id_idx on assist_session_calls (clinic_id, session_id);

-- +goose Down
drop table assist_session_calls;
drop table assist_sessions;
