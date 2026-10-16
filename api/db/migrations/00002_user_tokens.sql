-- +goose Up
-- Tokens de uso único enviados por e-mail (confirmação de endereço e
-- redefinição de senha). No banco fica só o hash.
-- tenancy: exempt pertence ao usuário (users.clinic_id) e é buscado pelo hash antes de haver access token
create table user_tokens (
  id         uuid primary key default gen_random_uuid(),
  user_id    uuid not null references users (id),
  purpose    text not null check (purpose in ('verify_email', 'reset_password')),
  token_hash text not null,
  expires_at timestamptz not null,
  used_at    timestamptz,
  created_at timestamptz not null default now()
);

create unique index user_tokens_token_hash_key on user_tokens (token_hash);
create index user_tokens_user_id_purpose_idx on user_tokens (user_id, purpose);

-- +goose Down
drop table user_tokens;
