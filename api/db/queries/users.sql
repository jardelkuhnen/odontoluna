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

-- name: ListUsers :many
-- Ativos primeiro; a busca olha nome e e-mail.
select * from users
where clinic_id = @clinic_id
  and (@q::text = '' or name ilike '%' || @q || '%' or email ilike '%' || @q || '%')
order by active desc, name, id
limit @page_limit offset @page_offset;

-- name: CountUsers :one
select count(*) from users
where clinic_id = @clinic_id
  and (@q::text = '' or name ilike '%' || @q || '%' or email ilike '%' || @q || '%');

-- name: ListProfessionals :many
select * from users
where clinic_id = @clinic_id and role = 'dentist' and active
order by name, id;

-- name: UpdateUser :one
update users
set name = @name, email = lower(@email::text), role = @role, cro = @cro, updated_at = now()
where id = @id and clinic_id = @clinic_id
returning *;

-- name: SetUserActive :one
update users
set active = @active, updated_at = now()
where id = @id and clinic_id = @clinic_id
returning *;

-- name: LockActiveAdmins :many
-- Trava os admins ativos da clínica: duas remoções simultâneas não deixam
-- a clínica sem admin.
select id from users
where clinic_id = @clinic_id and role = 'admin' and active
for update;
