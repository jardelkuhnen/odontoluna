-- Contas a pagar. "Em aberto" é paid_at nulo; conta arquivada nunca aparece.
-- Os filtros de lista (status, due, category, q) valem igual para a lista, a
-- exportação e os totais por grupo: o predicado é repetido em ListPayables e
-- PayableGroups e precisa mudar junto.

-- name: CreatePayable :one
insert into payables (
  clinic_id, description, supplier, category, amount_cents, due_date, method,
  recurrence, notes, created_by
) values (
  @clinic_id, @description, @supplier, @category, @amount_cents, @due_date, @method,
  @recurrence, @notes, @created_by
)
returning *;

-- name: CreateNextPayable :one
-- A próxima conta da repetição. previous_id é único: se a baixa foi desfeita
-- e refeita, o conflito não cria outra e a consulta não devolve linha.
insert into payables (
  clinic_id, description, supplier, category, amount_cents, due_date, method,
  recurrence, notes, created_by, previous_id
) values (
  @clinic_id, @description, @supplier, @category, @amount_cents, @due_date, @method,
  @recurrence, @notes, @created_by, @previous_id
)
on conflict (previous_id) do nothing
returning *;

-- name: GetPayable :one
select * from payables
where id = @id and clinic_id = @clinic_id and archived_at is null;

-- name: UpdatePayable :one
-- Só conta em aberto muda.
update payables set
  description = @description, supplier = @supplier, category = @category,
  amount_cents = @amount_cents, due_date = @due_date, method = @method,
  recurrence = @recurrence, notes = @notes, updated_at = now()
where id = @id and clinic_id = @clinic_id and paid_at is null and archived_at is null
returning *;

-- name: ArchivePayable :execrows
-- Só conta em aberto é arquivada.
update payables set archived_at = now(), updated_at = now()
where id = @id and clinic_id = @clinic_id and paid_at is null and archived_at is null;

-- name: PayPayable :one
update payables set paid_at = @paid_at, paid_by = @paid_by, updated_at = now()
where id = @id and clinic_id = @clinic_id and paid_at is null and archived_at is null
returning *;

-- name: UnpayPayable :one
update payables set paid_at = null, paid_by = null, updated_at = now()
where id = @id and clinic_id = @clinic_id and paid_at is not null and archived_at is null
returning *;

-- name: SetPayableAttachment :one
-- Registra o anexo como pendente (o arquivo ainda não foi enviado).
update payables set
  attachment_name = @name, attachment_content_type = @content_type,
  attachment_size_bytes = @size_bytes, attachment_confirmed_at = null, updated_at = now()
where id = @id and clinic_id = @clinic_id and archived_at is null
returning *;

-- name: ConfirmPayableAttachment :one
update payables set attachment_confirmed_at = now(), updated_at = now()
where id = @id and clinic_id = @clinic_id and archived_at is null and attachment_name is not null
returning *;

-- name: ClearPayableAttachment :exec
update payables set
  attachment_name = null, attachment_content_type = null,
  attachment_size_bytes = null, attachment_confirmed_at = null, updated_at = now()
where id = @id and clinic_id = @clinic_id;

-- name: ListPayables :many
-- @status: open (vencidas, hoje e a vencer), overdue, paid (vencimento no
-- mês) ou all. @due_limit limita só as contas a vencer; as vencidas e as
-- pagas ficam fora dele. Sem page_limit devolve tudo (exportação).
select p.* from payables p
where p.clinic_id = @clinic_id and p.archived_at is null
  and (@category::text = '' or p.category = @category)
  and (@q::text = '' or p.description ilike '%' || @q || '%' or p.supplier ilike '%' || @q || '%')
  and (
    (@status::text in ('open', 'all') and p.paid_at is null
      and (p.due_date < @today::date or sqlc.narg('due_limit')::date is null or p.due_date <= sqlc.narg('due_limit')::date))
    or (@status::text = 'overdue' and p.paid_at is null and p.due_date < @today::date)
    or (@status::text in ('paid', 'all') and p.paid_at is not null
      and p.due_date >= @month_start::date and p.due_date < @month_end::date)
  )
order by (p.paid_at is not null), case when p.paid_at is null then p.due_date end, p.paid_at desc, p.created_at, p.id
limit sqlc.narg('page_limit')::int offset @page_offset::int;

-- name: PayableGroups :many
-- Quantidade e soma de cada grupo (overdue, due_today, upcoming, paid) do
-- conjunto filtrado inteiro, não só da página. Mesmo predicado de ListPayables.
select
  (case
    when p.paid_at is not null then 'paid'
    when p.due_date < @today::date then 'overdue'
    when p.due_date = @today::date then 'due_today'
    else 'upcoming'
  end)::text as grp,
  count(*)::bigint as total,
  coalesce(sum(p.amount_cents), 0)::bigint as total_cents
from payables p
where p.clinic_id = @clinic_id and p.archived_at is null
  and (@category::text = '' or p.category = @category)
  and (@q::text = '' or p.description ilike '%' || @q || '%' or p.supplier ilike '%' || @q || '%')
  and (
    (@status::text in ('open', 'all') and p.paid_at is null
      and (p.due_date < @today::date or sqlc.narg('due_limit')::date is null or p.due_date <= sqlc.narg('due_limit')::date))
    or (@status::text = 'overdue' and p.paid_at is null and p.due_date < @today::date)
    or (@status::text in ('paid', 'all') and p.paid_at is not null
      and p.due_date >= @month_start::date and p.due_date < @month_end::date)
  )
group by 1;

-- name: PayableIndicators :one
-- Indicadores do painel: não dependem dos filtros da lista.
select
  count(*) filter (where paid_at is null and due_date < @today::date)::bigint as overdue_count,
  coalesce(sum(amount_cents) filter (where paid_at is null and due_date < @today::date), 0)::bigint as overdue_cents,
  coalesce(sum(amount_cents) filter (where paid_at is null and due_date = @today::date), 0)::bigint as due_today_cents,
  coalesce(sum(amount_cents) filter (
    where paid_at is null and due_date > @today::date and due_date <= @week_end::date), 0)::bigint as next_week_cents,
  coalesce(sum(amount_cents) filter (
    where paid_at is not null and due_date >= @month_start::date and due_date < @month_end::date), 0)::bigint as paid_month_cents,
  coalesce(sum(amount_cents) filter (
    where due_date >= @month_start::date and due_date < @month_end::date), 0)::bigint as planned_month_cents
from payables
where clinic_id = @clinic_id and archived_at is null;

-- name: PayableMonthByCategory :many
-- Despesas do mês (pagas e em aberto, vencimento no mês), da maior para a menor.
select category, sum(amount_cents)::bigint as total_cents
from payables
where clinic_id = @clinic_id and archived_at is null
  and due_date >= @month_start::date and due_date < @month_end::date
group by category
order by total_cents desc, category;
