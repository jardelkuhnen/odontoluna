-- name: CreateUser :one
insert into users (clinic_id, name, email, password_hash, role, cro, email_verified_at)
values (@clinic_id, @name, lower(@email::text), @password_hash, @role, @cro, @email_verified_at)
returning *;

-- name: GetUser :one
select * from users
where id = @id and clinic_id = @clinic_id;
