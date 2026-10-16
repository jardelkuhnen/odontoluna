-- Tokens de e-mail pertencem ao usuário (users.clinic_id) e são usados
-- antes de haver access token; por isso nenhuma query filtra por clinic_id.
-- As queries sobre users servem ao uso do token (confirmar e-mail, trocar
-- a senha), em que o usuário vem do token.

-- name: CreateUserToken :exec
-- tenancy: exempt ver topo do arquivo
insert into user_tokens (user_id, purpose, token_hash, expires_at)
values (@user_id, @purpose, @token_hash, @expires_at);

-- name: GetUserTokenForUpdate :one
-- tenancy: exempt ver topo do arquivo
select * from user_tokens
where token_hash = @token_hash and purpose = @purpose
for update;

-- name: UseUserTokens :exec
-- Marca como usados todos os tokens pendentes do usuário com o propósito:
-- ao usar um token e ao emitir outro (só o último link vale).
-- tenancy: exempt ver topo do arquivo
update user_tokens
set used_at = now()
where user_id = @user_id and purpose = @purpose and used_at is null;

-- name: MarkUserEmailVerified :exec
-- tenancy: exempt ver topo do arquivo
update users
set email_verified_at = coalesce(email_verified_at, now()), updated_at = now()
where id = @id;

-- name: SetUserPassword :exec
-- tenancy: exempt ver topo do arquivo
update users
set password_hash = @password_hash, updated_at = now()
where id = @id;
