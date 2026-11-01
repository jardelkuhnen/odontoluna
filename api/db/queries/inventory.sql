-- Materiais, ficha técnica e movimentações de estoque. stock_movements é
-- append-only (gatilho no banco): não há UPDATE nem DELETE dela aqui.

-- name: ListMaterials :many
select id, name, unit, min_stock::float8 as min_stock, active, balance::float8 as balance, below_min, created_at, updated_at
from material_balances
where clinic_id = @clinic_id
  and (@below_min::bool is false or below_min)
  and (@search::text = '' or name ilike '%' || @search || '%')
order by name, id
limit @page_limit offset @page_offset;

-- name: CountMaterials :one
select count(*) from material_balances
where clinic_id = @clinic_id
  and (@below_min::bool is false or below_min)
  and (@search::text = '' or name ilike '%' || @search || '%');

-- name: GetMaterial :one
select id, name, unit, min_stock::float8 as min_stock, active, balance::float8 as balance, below_min, created_at, updated_at
from material_balances
where id = @id and clinic_id = @clinic_id;

-- name: InsertMaterial :one
insert into materials (clinic_id, name, unit, min_stock)
values (@clinic_id, @name, @unit, @min_stock::float8)
returning id;

-- name: UpdateMaterial :execrows
update materials
set name = @name, unit = @unit, min_stock = @min_stock::float8, active = @active, updated_at = now()
where id = @id and clinic_id = @clinic_id;

-- name: InsertStockMovement :exec
insert into stock_movements (clinic_id, material_id, kind, quantity, unit_cost_cents, reason, appointment_id, plan_session_id, created_by)
values (@clinic_id, @material_id, @kind, @quantity::float8, @unit_cost_cents, @reason, @appointment_id, @plan_session_id, @created_by);

-- name: ListStockMovements :many
select id, material_id, kind, quantity::float8 as quantity, unit_cost_cents, reason, appointment_id, created_by, created_at
from stock_movements
where clinic_id = @clinic_id and material_id = @material_id
order by created_at desc, id
limit @page_limit offset @page_offset;

-- name: CountStockMovements :one
select count(*) from stock_movements
where clinic_id = @clinic_id and material_id = @material_id;

-- name: LockMaterial :one
-- Trava o material até o fim da transação: o ajuste calcula a diferença
-- sobre o saldo e dois lançamentos simultâneos não podem ler o mesmo saldo.
select balance::float8 as balance
from material_balances mb
join materials m on m.clinic_id = mb.clinic_id and m.id = mb.id
where mb.id = @id and mb.clinic_id = @clinic_id
for update of m;

-- name: ListProcedureMaterials :many
select pm.material_id, m.name as material_name, m.unit, pm.quantity::float8 as quantity
from procedure_materials pm
join materials m on m.clinic_id = pm.clinic_id and m.id = pm.material_id
where pm.clinic_id = @clinic_id and pm.procedure_id = @procedure_id
order by m.name, pm.material_id;

-- name: DeleteProcedureMaterials :exec
delete from procedure_materials
where clinic_id = @clinic_id and procedure_id = @procedure_id;

-- name: InsertProcedureMaterial :exec
insert into procedure_materials (clinic_id, procedure_id, material_id, quantity)
values (@clinic_id, @procedure_id, @material_id, @quantity::float8);

-- name: AppointmentSheetConsumption :many
-- O que a ficha técnica manda baixar: procedimentos feitos na consulta vezes
-- a quantidade de cada material, com os materiais iguais somados.
select pm.material_id, m.name as material_name, m.unit, round(sum(ap.quantity * pm.quantity), 3)::float8 as quantity
from appointment_procedures ap
join procedure_materials pm on pm.clinic_id = ap.clinic_id and pm.procedure_id = ap.procedure_id
join materials m on m.clinic_id = pm.clinic_id and m.id = pm.material_id
where ap.clinic_id = @clinic_id and ap.appointment_id = @appointment_id
group by pm.material_id, m.name, m.unit
having round(sum(ap.quantity * pm.quantity), 3) > 0
order by m.name, pm.material_id;

-- name: AppointmentNetConsumption :many
-- Baixa líquida da consulta por material (baixas menos estornos), em
-- quantidade positiva; só o que ainda está baixado.
select material_id, (-sum(quantity))::float8 as quantity
from stock_movements
where clinic_id = @clinic_id and appointment_id = @appointment_id
  and kind in ('consumption', 'consumption_reversal')
group by material_id
having sum(quantity) <> 0
order by material_id;

-- name: SessionNetConsumption :many
-- O que a sessão do plano ainda tem baixado por material (baixas menos
-- estornos), em quantidade positiva.
select material_id, (-sum(quantity))::float8 as quantity
from stock_movements
where clinic_id = @clinic_id and plan_session_id = @plan_session_id
group by material_id
having sum(quantity) <> 0
order by material_id;

-- name: CountClinicMaterials :one
-- Quantos dos ids informados são materiais da clínica.
select count(*) from materials
where clinic_id = @clinic_id and id = any(@ids::uuid[]);
