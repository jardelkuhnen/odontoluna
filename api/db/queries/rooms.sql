-- name: ListRooms :many
select * from rooms
where clinic_id = @clinic_id and archived_at is null
order by position, lower(name), id;

-- name: CreateRoom :one
-- Sem posição, a sala vai para o fim da lista.
insert into rooms (clinic_id, name, color, position)
values (
  @clinic_id, @name, @color,
  coalesce(sqlc.narg(position)::int, (
    select coalesce(max(position) + 1, 0) from rooms
    where clinic_id = @clinic_id and archived_at is null
  ))
)
returning *;

-- name: UpdateRoom :one
update rooms set name = @name, color = @color, position = @position, updated_at = now()
where id = @id and clinic_id = @clinic_id and archived_at is null
returning *;

-- name: ArchiveRoom :execrows
update rooms set archived_at = now(), updated_at = now()
where id = @id and clinic_id = @clinic_id and archived_at is null;
