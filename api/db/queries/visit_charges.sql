-- name: InsertVisitCharge :one
insert into visit_charges (
  clinic_id, patient_id, kind, plan_id, item_id, session_id, procedure_id, appointment_id, amount_cents, charge_date
) values (
  @clinic_id, @patient_id, @kind, @plan_id, @item_id, @session_id, @procedure_id, @appointment_id, @amount_cents, @charge_date
)
returning id;

-- name: LockVisitCharge :one
-- Trava a cobrança até o fim da transação: pagamentos, estornos e descontos
-- da mesma cobrança não calculam o saldo ao mesmo tempo.
select id, status, amount_cents, discount_cents from visit_charges
where id = @id and clinic_id = @clinic_id
for update;

-- name: LockActiveChargeOfSession :one
select id, status, amount_cents, discount_cents from visit_charges
where clinic_id = @clinic_id and session_id = @session_id and status <> 'cancelled'
for update;

-- name: ActiveChargeExists :one
-- Já existe cobrança ativa da sessão?
select exists (
  select 1 from visit_charges
  where clinic_id = @clinic_id and session_id = @session_id and status <> 'cancelled'
);

-- name: ActiveProcedureChargeExists :one
-- A consulta já tem cobrança ativa de procedimento avulso?
select exists (
  select 1 from visit_charges
  where clinic_id = @clinic_id and appointment_id = @appointment_id and kind = 'procedure' and status <> 'cancelled'
);

-- name: LockActiveProcedureChargesOfAppointment :many
select id, status, amount_cents, discount_cents from visit_charges
where clinic_id = @clinic_id and appointment_id = @appointment_id and kind = 'procedure' and status <> 'cancelled'
order by created_at, id
for update;

-- name: ListChargeableProcedures :many
-- Procedimentos registrados na consulta que geram cobrança pelo preço do
-- catálogo. Ficam de fora os das sessões de plano (plan_item_id: o fixo está
-- no orçamento aceito do plano e a manutenção tem a cobrança da sessão) e os
-- que o paciente já tem num item de orçamento aceito.
select p.id as procedure_id, p.price_cents, ap.quantity::float8 as quantity
from appointment_procedures ap
join procedures p on p.id = ap.procedure_id and p.clinic_id = ap.clinic_id
where ap.clinic_id = @clinic_id and ap.appointment_id = @appointment_id
  and ap.plan_item_id is null and p.price_cents > 0
  and not exists (
    select 1 from quote_items qi
    join quotes q on q.id = qi.quote_id and q.clinic_id = qi.clinic_id
    where qi.clinic_id = ap.clinic_id and qi.procedure_id = ap.procedure_id
      and q.patient_id = @patient_id and q.status = 'accepted'
  )
order by ap.created_at, ap.id;

-- name: VisitChargeLedger :one
-- Soma do que foi pago e estornado na cobrança.
select
  coalesce(sum(amount_cents) filter (where kind = 'payment'), 0)::bigint as paid_cents,
  coalesce(sum(amount_cents) filter (where kind = 'refund'), 0)::bigint as refunded_cents
from payments
where clinic_id = @clinic_id and visit_charge_id = @visit_charge_id;

-- name: SetVisitChargeStatus :exec
update visit_charges set status = @status, updated_at = now()
where id = @id and clinic_id = @clinic_id;

-- name: SetVisitChargeDiscount :exec
update visit_charges
set discount_cents = @discount_cents, discount_reason = @discount_reason, discounted_by = @discounted_by,
    status = @status, updated_at = now()
where id = @id and clinic_id = @clinic_id;

-- name: CancelVisitCharge :exec
update visit_charges
set status = 'cancelled', cancelled_at = now(), cancel_reason = @cancel_reason, updated_at = now()
where id = @id and clinic_id = @clinic_id;

-- name: GetVisitCharge :one
select vc.*, pt.full_name as patient_name, pr.name as procedure_name,
  coalesce((select sum(p.amount_cents) from payments p
    where p.clinic_id = vc.clinic_id and p.visit_charge_id = vc.id and p.kind = 'payment'), 0)::bigint as paid_cents,
  coalesce((select sum(p.amount_cents) from payments p
    where p.clinic_id = vc.clinic_id and p.visit_charge_id = vc.id and p.kind = 'refund'), 0)::bigint as refunded_cents
from visit_charges vc
join patients pt on pt.id = vc.patient_id and pt.clinic_id = vc.clinic_id
join procedures pr on pr.id = vc.procedure_id and pr.clinic_id = vc.clinic_id
where vc.id = @id and vc.clinic_id = @clinic_id;

-- name: ListVisitCharges :many
select vc.*, pt.full_name as patient_name, pr.name as procedure_name,
  coalesce((select sum(p.amount_cents) from payments p
    where p.clinic_id = vc.clinic_id and p.visit_charge_id = vc.id and p.kind = 'payment'), 0)::bigint as paid_cents,
  coalesce((select sum(p.amount_cents) from payments p
    where p.clinic_id = vc.clinic_id and p.visit_charge_id = vc.id and p.kind = 'refund'), 0)::bigint as refunded_cents
from visit_charges vc
join patients pt on pt.id = vc.patient_id and pt.clinic_id = vc.clinic_id
join procedures pr on pr.id = vc.procedure_id and pr.clinic_id = vc.clinic_id
where vc.clinic_id = @clinic_id
  and (sqlc.narg(patient_id)::uuid is null or vc.patient_id = sqlc.narg(patient_id)::uuid)
  and (sqlc.narg(plan_id)::uuid is null or vc.plan_id = sqlc.narg(plan_id)::uuid)
  and (sqlc.narg(status)::text is null or vc.status = sqlc.narg(status)::text)
order by vc.charge_date desc, vc.created_at desc, vc.id;
