-- Refresh tokens pertencem ao usuário (users.clinic_id) e são usados antes
-- de haver access token; por isso nenhuma query filtra por clinic_id.

-- name: CreateRefreshToken :one
-- tenancy: exempt ver topo do arquivo
insert into refresh_tokens (user_id, token_hash, expires_at)
values (@user_id, @token_hash, @expires_at)
returning *;

-- name: GetRefreshTokenForUpdate :one
-- tenancy: exempt ver topo do arquivo
select * from refresh_tokens
where token_hash = @token_hash
for update;

-- name: RevokeRefreshToken :exec
-- tenancy: exempt ver topo do arquivo
update refresh_tokens
set revoked_at = now()
where id = @id and revoked_at is null;

-- name: RevokeUserRefreshTokens :exec
-- tenancy: exempt ver topo do arquivo
update refresh_tokens
set revoked_at = now()
where user_id = @user_id and revoked_at is null;
