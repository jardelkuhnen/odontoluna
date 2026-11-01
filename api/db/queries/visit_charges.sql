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
-- Linhas da consulta que geram cobrança pelo preço do catálogo: as que não
-- são de sessão de plano (plan_item_id: coberta pelo orçamento do plano; a
-- manutenção tem a cobrança da sessão) nem cobertas por item de orçamento
-- avulso (quote_item_id, gravado por CoverProcedures).
select p.id as procedure_id, p.price_cents, ap.quantity::float8 as quantity
from appointment_procedures ap
join procedures p on p.id = ap.procedure_id and p.clinic_id = ap.clinic_id
where ap.clinic_id = @clinic_id and ap.appointment_id = @appointment_id
  and ap.plan_item_id is null and ap.quote_item_id is null and p.price_cents > 0
order by ap.created_at, ap.id;

-- name: LockPatientQuotes :many
-- Trava os orçamentos avulsos aceitos do paciente até o fim da transação:
-- duas consultas concluídas ao mesmo tempo não consomem o mesmo saldo.
select id from quotes
where clinic_id = @clinic_id and patient_id = @patient_id and status = 'accepted' and plan_id is null
order by number
for update;

-- name: ListQuoteItemBalances :many
-- Saldo de cada item de orçamento avulso aceito do paciente: a quantidade do
-- item menos o consumido por consultas concluídas, do orçamento mais antigo
-- ao mais novo.
select qi.id as quote_item_id, q.id as quote_id, q.number as quote_number, qi.procedure_id,
  (qi.quantity - coalesce((
    select sum(ap.quantity) from appointment_procedures ap
    join appointments a on a.id = ap.appointment_id and a.clinic_id = ap.clinic_id
    where ap.clinic_id = qi.clinic_id and ap.quote_item_id = qi.id and a.status = 'completed'
  ), 0))::float8 as remaining
from quote_items qi
join quotes q on q.id = qi.quote_id and q.clinic_id = qi.clinic_id
where qi.clinic_id = @clinic_id and q.patient_id = @patient_id and q.status = 'accepted' and q.plan_id is null
order by q.number, qi.position;

-- name: ListUncoveredProcedureLines :many
-- Linhas lançadas à mão e ainda sem vínculo com orçamento.
select id, procedure_id, quantity::float8 as quantity, created_by from appointment_procedures
where clinic_id = @clinic_id and appointment_id = @appointment_id and plan_item_id is null and quote_item_id is null
order by created_at, id;

-- name: SetProcedureLineCoverage :exec
-- Fixa a linha na quantidade coberta pelo item de orçamento.
update appointment_procedures set quantity = @quantity::float8, quote_item_id = @quote_item_id
where id = @id and clinic_id = @clinic_id;

-- name: InsertProcedureLinePiece :exec
-- Pedaço de uma linha dividida, coberto por um item de orçamento ou, sem
-- ele, a cobrar.
insert into appointment_procedures (clinic_id, appointment_id, procedure_id, quote_item_id, quantity, created_by)
values (@clinic_id, @appointment_id, @procedure_id, sqlc.narg(quote_item_id), @quantity::float8, @created_by);

-- name: ClearProcedureCoverage :exec
-- Reabrir a consulta devolve o saldo dos itens de orçamento.
update appointment_procedures set quote_item_id = null
where clinic_id = @clinic_id and appointment_id = @appointment_id and quote_item_id is not null;

-- name: GetAppointmentPatient :one
select patient_id from appointments where id = @id and clinic_id = @clinic_id;

-- name: ListProcedureLinesForPreview :many
-- O que foi feito na consulta, com o que cobre cada linha: item de plano,
-- orçamento avulso (número) ou nada, e o preço do catálogo.
select ap.id, ap.procedure_id, pr.name as procedure_name, pr.price_cents, ap.quantity::float8 as quantity,
  ap.plan_item_id, q.id as quote_id, q.number as quote_number
from appointment_procedures ap
join procedures pr on pr.id = ap.procedure_id and pr.clinic_id = ap.clinic_id
left join quote_items qi on qi.id = ap.quote_item_id and qi.clinic_id = ap.clinic_id
left join quotes q on q.id = qi.quote_id and q.clinic_id = qi.clinic_id
where ap.clinic_id = @clinic_id and ap.appointment_id = @appointment_id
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
