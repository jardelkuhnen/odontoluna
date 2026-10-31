-- Pagamentos e estornos são só inseridos (a tabela é append-only). Todo
-- cálculo de saldo roda depois de LockPayableQuote, que serializa as
-- escritas do mesmo orçamento.

-- name: LockPayableQuote :one
-- Trava o orçamento até o fim da transação: dois pagamentos simultâneos do
-- mesmo orçamento não calculam o saldo ao mesmo tempo. Devolve o que o
-- pagamento precisa do orçamento, para não ler por outra conexão do pool.
select id, patient_id, status, total_cents from quotes
where id = @id and clinic_id = @clinic_id
for update;

-- name: GetPayment :one
select * from payments
where id = @id and clinic_id = @clinic_id;

-- name: InsertPayment :one
insert into payments (
  clinic_id, patient_id, quote_id, visit_charge_id, kind, method, installments, amount_cents,
  paid_at, refund_of_id, reason, created_by
) values (
  @clinic_id, @patient_id, @quote_id, @visit_charge_id, @kind, @method, @installments, @amount_cents,
  @paid_at, @refund_of_id, @reason, @created_by
)
returning *;

-- name: QuoteLedger :one
-- Soma do que foi pago e estornado no orçamento.
select
  coalesce(sum(amount_cents) filter (where kind = 'payment'), 0)::bigint as paid_cents,
  coalesce(sum(amount_cents) filter (where kind = 'refund'), 0)::bigint as refunded_cents
from payments
where clinic_id = @clinic_id and quote_id = @quote_id;

-- name: RefundedOf :one
-- Soma dos estornos já feitos sobre um pagamento.
select coalesce(sum(amount_cents), 0)::bigint from payments
where clinic_id = @clinic_id and refund_of_id = @payment_id;

-- name: ListPatientPayments :many
select * from payments
where clinic_id = @clinic_id and patient_id = @patient_id
order by paid_at desc, created_at desc, id;

-- name: PatientQuoteBalances :many
-- Saldo de cada orçamento aceito do paciente.
select
  q.id as quote_id, q.number, q.total_cents,
  coalesce(sum(p.amount_cents) filter (where p.kind = 'payment'), 0)::bigint as paid_cents,
  coalesce(sum(p.amount_cents) filter (where p.kind = 'refund'), 0)::bigint as refunded_cents
from quotes q
left join payments p on p.clinic_id = q.clinic_id and p.quote_id = q.id
where q.clinic_id = @clinic_id and q.patient_id = @patient_id and q.status = 'accepted'
group by q.id, q.number, q.total_cents
order by q.number desc;
