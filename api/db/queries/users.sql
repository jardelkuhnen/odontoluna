-- name: CreateUser :one
insert into users (clinic_id, name, email, password_hash, role, cro, email_verified_at)
values (@clinic_id, @name, lower(@email::text), @password_hash, @role, @cro, @email_verified_at)
returning *;

-- name: GetUser :one
select * from users
where id = @id and clinic_id = @clinic_id;

-- name: GetUserByEmail :one
-- tenancy: exempt login: ainda não há token com a clínica
select * from users
where email = lower(@email::text);

-- name: GetUserByID :one
-- tenancy: exempt refresh: o usuário vem do refresh token, antes de haver access token
select * from users
where id = @id;
