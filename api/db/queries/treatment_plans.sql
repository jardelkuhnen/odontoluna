-- name: LockPlanNumbering :exec
-- Serializa a criação de planos da clínica: sem isso duas transações
-- calculariam o mesmo número.
select id from clinics where id = @clinic_id for update;

-- name: CreatePlan :one
insert into treatment_plans (clinic_id, patient_id, dentist_id, number, title, kind, notes)
values (
  @clinic_id, @patient_id, @dentist_id,
  (select coalesce(max(number), 0) + 1 from treatment_plans where clinic_id = @clinic_id),
  @title, @kind, @notes
)
returning id;

-- name: LockPlan :one
-- Trava o plano até o fim da transação e devolve o estado atual.
select * from treatment_plans
where id = @id and clinic_id = @clinic_id
for update;

-- name: UpdatePlan :exec
update treatment_plans set
  dentist_id = @dentist_id, title = @title, kind = @kind, notes = @notes, updated_at = now()
where id = @id and clinic_id = @clinic_id;

-- name: SetPlanStatus :exec
update treatment_plans set
  status = @status, close_reason = @close_reason, updated_at = now()
where id = @id and clinic_id = @clinic_id;

-- name: GetPlan :one
select p.*, pt.full_name as patient_name, u.name as dentist_name
from treatment_plans p
join patients pt on pt.id = p.patient_id and pt.clinic_id = p.clinic_id
left join users u on u.id = p.dentist_id and u.clinic_id = p.clinic_id
where p.id = @id and p.clinic_id = @clinic_id;

-- ListPlans e CountPlans têm os mesmos filtros (mantenha iguais).

-- name: ListPlans :many
select p.*, pt.full_name as patient_name, u.name as dentist_name
from treatment_plans p
join patients pt on pt.id = p.patient_id and pt.clinic_id = p.clinic_id
left join users u on u.id = p.dentist_id and u.clinic_id = p.clinic_id
where p.clinic_id = @clinic_id
  and (sqlc.narg(patient_id)::uuid is null or p.patient_id = sqlc.narg(patient_id)::uuid)
  and (sqlc.narg(status)::text is null or p.status = sqlc.narg(status)::text)
order by p.number desc
limit @page_limit offset @page_offset;

-- name: CountPlans :one
select count(*) from treatment_plans
where clinic_id = @clinic_id
  and (sqlc.narg(patient_id)::uuid is null or patient_id = sqlc.narg(patient_id)::uuid)
  and (sqlc.narg(status)::text is null or status = sqlc.narg(status)::text);

-- name: NextItemPosition :one
select coalesce(max(position), -1)::int + 1 from treatment_plan_items
where clinic_id = @clinic_id and plan_id = @plan_id;

-- name: InsertPlanItem :one
insert into treatment_plan_items (
  clinic_id, plan_id, procedure_id, dentist_id, item_type, description, tooth, position,
  sessions, unit_price_cents, discount_cents, total_cents, interval_days
) values (
  @clinic_id, @plan_id, @procedure_id, @dentist_id, @item_type, @description, @tooth, @position,
  @sessions, @unit_price_cents, @discount_cents, @total_cents, @interval_days
)
returning id;

-- name: UpdatePlanItem :exec
update treatment_plan_items set
  procedure_id = @procedure_id, dentist_id = @dentist_id, description = @description, tooth = @tooth,
  sessions = @sessions, unit_price_cents = @unit_price_cents, discount_cents = @discount_cents,
  total_cents = @total_cents, interval_days = @interval_days
where id = @id and clinic_id = @clinic_id and plan_id = @plan_id;

-- name: DeletePlanItem :execrows
delete from treatment_plan_items
where id = @id and clinic_id = @clinic_id and plan_id = @plan_id;

-- name: GetPlanItem :one
select * from treatment_plan_items
where id = @id and clinic_id = @clinic_id and plan_id = @plan_id;

-- name: ListPlanItems :many
select * from treatment_plan_items
where clinic_id = @clinic_id and plan_id = @plan_id
order by position;

-- name: InsertMaintenancePrice :exec
insert into treatment_plan_maintenance_prices (clinic_id, item_id, price_cents, starts_on, created_by)
values (@clinic_id, @item_id, @price_cents, @starts_on, @created_by);

-- name: ListPlanMaintenancePrices :many
-- Histórico de todas as manutenções do plano, do início mais antigo ao mais novo.
select pr.* from treatment_plan_maintenance_prices pr
join treatment_plan_items it on it.id = pr.item_id and it.clinic_id = pr.clinic_id
where pr.clinic_id = @clinic_id and it.plan_id = @plan_id
order by pr.item_id, pr.starts_on;

-- name: PlanItemsInAcceptedQuote :many
-- Itens do plano que já constam de um orçamento aceito (inclusive a linha
-- informativa da manutenção).
select distinct qi.plan_item_id::uuid as plan_item_id
from quote_items qi
join quotes q on q.id = qi.quote_id and q.clinic_id = qi.clinic_id
where qi.clinic_id = @clinic_id and q.plan_id = @plan_id and q.status = 'accepted'
  and qi.plan_item_id is not null;

-- name: PlanHasAcceptedQuote :one
select exists (
  select 1 from quotes
  where clinic_id = @clinic_id and plan_id = @plan_id and status = 'accepted'
);

-- name: PlanHasOpenQuote :one
select exists (
  select 1 from quotes
  where clinic_id = @clinic_id and plan_id = @plan_id and status in ('draft', 'presented')
);
