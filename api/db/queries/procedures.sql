-- name: ListProcedureCategories :many
select * from procedure_categories
where clinic_id = @clinic_id and archived_at is null
order by position, lower(name), id;

-- name: CreateProcedureCategory :one
-- Sem posição, a categoria vai para o fim da lista. Posição repetida é
-- permitida (criação simultânea ou escolha do admin): a listagem desempata
-- pelo nome.
insert into procedure_categories (clinic_id, name, position)
values (
  @clinic_id, @name,
  coalesce(sqlc.narg(position)::int, (
    select coalesce(max(position) + 1, 0) from procedure_categories
    where clinic_id = @clinic_id and archived_at is null
  ))
)
returning *;

-- name: UpdateProcedureCategory :one
update procedure_categories set name = @name, position = @position, updated_at = now()
where id = @id and clinic_id = @clinic_id and archived_at is null
returning *;

-- name: ArchiveProcedureCategory :execrows
update procedure_categories set archived_at = now(), updated_at = now()
where id = @id and clinic_id = @clinic_id and archived_at is null;

-- name: LockProcedureCategory :one
-- Trava a categoria até o fim da transação e diz se está ativa. Serializa
-- arquivar a categoria com criar ou mover procedimento para ela: a FK não
-- olha archived_at nem conflita com o UPDATE que arquiva.
select (archived_at is null)::bool as active from procedure_categories
where id = @id and clinic_id = @clinic_id
for update;

-- name: HasProcedureCategories :one
-- Conta também as arquivadas: o catálogo padrão só entra em clínica sem
-- nenhuma categoria.
select exists (
  select 1 from procedure_categories where clinic_id = @clinic_id
);

-- name: CountActiveProceduresInCategory :one
select count(*) from procedures
where clinic_id = @clinic_id and category_id = @category_id and archived_at is null;

-- ListProcedures e CountProcedures têm os mesmos filtros (mantenha iguais).
-- Padrão: '' ou LIKE já escapado ("%resina%"), buscado no nome (sem acento)
-- e no código.

-- name: ListProcedures :many
select p.* from procedures p
join procedure_categories c on c.clinic_id = p.clinic_id and c.id = p.category_id
where p.clinic_id = @clinic_id
  and p.archived_at is null
  and (sqlc.narg(category_id)::uuid is null or p.category_id = sqlc.narg(category_id)::uuid)
  and (@pattern::text = ''
    or immutable_unaccent(lower(p.name)) like immutable_unaccent(lower(@pattern::text))
    or lower(coalesce(p.code, '')) like lower(@pattern::text))
order by c.position, lower(c.name), immutable_unaccent(lower(p.name)), p.id
limit @page_limit offset @page_offset;

-- name: CountProcedures :one
select count(*) from procedures p
where p.clinic_id = @clinic_id
  and p.archived_at is null
  and (sqlc.narg(category_id)::uuid is null or p.category_id = sqlc.narg(category_id)::uuid)
  and (@pattern::text = ''
    or immutable_unaccent(lower(p.name)) like immutable_unaccent(lower(@pattern::text))
    or lower(coalesce(p.code, '')) like lower(@pattern::text));

-- name: CreateProcedure :one
insert into procedures (
  clinic_id, category_id, code, name, description, price_cents, duration_minutes
) values (
  @clinic_id, @category_id, @code, @name, @description, @price_cents, @duration_minutes
)
returning *;

-- name: UpdateProcedure :one
update procedures set
  category_id = @category_id, code = @code, name = @name, description = @description,
  price_cents = @price_cents, duration_minutes = @duration_minutes, updated_at = now()
where id = @id and clinic_id = @clinic_id and archived_at is null
returning *;

-- name: ArchiveProcedure :execrows
update procedures set archived_at = now(), updated_at = now()
where id = @id and clinic_id = @clinic_id and archived_at is null;

-- name: GetProcedure :one
select * from procedures
where id = @id and clinic_id = @clinic_id and archived_at is null;
