-- name: InsertVisitCharge :one
insert into visit_charges (
  clinic_id, patient_id, plan_id, item_id, session_id, appointment_id, amount_cents, charge_date
) values (
  @clinic_id, @patient_id, @plan_id, @item_id, @session_id, @appointment_id, @amount_cents, @charge_date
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
select vc.*, pt.full_name as patient_name,
  coalesce((select sum(p.amount_cents) from payments p
    where p.clinic_id = vc.clinic_id and p.visit_charge_id = vc.id and p.kind = 'payment'), 0)::bigint as paid_cents,
  coalesce((select sum(p.amount_cents) from payments p
    where p.clinic_id = vc.clinic_id and p.visit_charge_id = vc.id and p.kind = 'refund'), 0)::bigint as refunded_cents
from visit_charges vc
join patients pt on pt.id = vc.patient_id and pt.clinic_id = vc.clinic_id
where vc.id = @id and vc.clinic_id = @clinic_id;

-- name: ListVisitCharges :many
select vc.*, pt.full_name as patient_name,
  coalesce((select sum(p.amount_cents) from payments p
    where p.clinic_id = vc.clinic_id and p.visit_charge_id = vc.id and p.kind = 'payment'), 0)::bigint as paid_cents,
  coalesce((select sum(p.amount_cents) from payments p
    where p.clinic_id = vc.clinic_id and p.visit_charge_id = vc.id and p.kind = 'refund'), 0)::bigint as refunded_cents
from visit_charges vc
join patients pt on pt.id = vc.patient_id and pt.clinic_id = vc.clinic_id
where vc.clinic_id = @clinic_id
  and (sqlc.narg(patient_id)::uuid is null or vc.patient_id = sqlc.narg(patient_id)::uuid)
  and (sqlc.narg(plan_id)::uuid is null or vc.plan_id = sqlc.narg(plan_id)::uuid)
  and (sqlc.narg(status)::text is null or vc.status = sqlc.narg(status)::text)
order by vc.charge_date desc, vc.created_at desc, vc.id;
