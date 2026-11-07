-- +goose Up
-- Reserva curta da conversa (JBK-108, ADR 0010). Quem processa uma mensagem
-- grava um token e um prazo na linha da sessão em vez de manter uma
-- transação e um `select … for update` abertos durante a chamada à IA.
-- Linhas existentes ficam livres (null).

alter table assist_sessions
  add column processing_token uuid,
  add column processing_until timestamptz,
  add constraint assist_sessions_lease_pair
    check ((processing_token is null) = (processing_until is null));

-- +goose Down
alter table assist_sessions
  drop constraint assist_sessions_lease_pair,
  drop column processing_until,
  drop column processing_token;
