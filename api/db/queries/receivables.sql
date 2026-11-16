-- Parcelas de orçamento aceito. O valor pago não é gravado: sai do livro
-- payments (docs/adr/0013). A troca das parcelas roda depois de
-- LockPayableQuote, que serializa as escritas do mesmo orçamento.

-- name: ListQuoteInstallments :many
select * from quote_installments
where clinic_id = @clinic_id and quote_id = @quote_id
order by number;

-- name: DeleteQuoteInstallments :exec
delete from quote_installments
where clinic_id = @clinic_id and quote_id = @quote_id;

-- name: InsertQuoteInstallment :exec
insert into quote_installments (clinic_id, quote_id, number, due_date, amount_cents, method)
values (@clinic_id, @quote_id, @number, @due_date, @amount_cents, @method);

-- Contas a receber (GET /receivables): leitura das três origens. Não há
-- tabela de conta a receber; o service monta as linhas e aplica status,
-- vencimento e agrupamento em Go (funções puras). Os filtros de dentista e de
-- busca (@name_pattern, @quote_number) valem igual nas três queries e
-- precisam mudar juntos. Só entra o que pode virar linha: com saldo em aberto,
-- com vencimento no mês (conta prevista) ou com lançamento do livro no mês
-- (conta quitada ou estornada no mês: "Recebidas" é pelo dia do pagamento,
-- qualquer que seja o vencimento; o Go confere o dia exato). As quitadas fora
-- disso não aparecem.
-- O líquido pago (pagamentos menos estornos) e o último pagamento (forma de
-- recebimento da conta quitada) saem do livro payments; o dia de cada
-- lançamento, de ListReceivableLedger.

-- name: ListReceivableInstallments :many
-- Parcelas dos orçamentos aceitos, com todas as parcelas do orçamento: o
-- valor pago de cada uma depende das anteriores.
select
  q.id as quote_id, q.patient_id, pt.full_name as patient_name, q.number as quote_number,
  np.net_paid_cents, coalesce(lp.method, '')::text as last_method, lp.installments as last_installments,
  qi.id as installment_id, qi.number as installment_number, qi.due_date, qi.amount_cents, qi.method
from quotes q
join patients pt on pt.id = q.patient_id and pt.clinic_id = q.clinic_id
join quote_installments qi on qi.quote_id = q.id and qi.clinic_id = q.clinic_id
cross join lateral (
  select coalesce(sum(case p.kind when 'payment' then p.amount_cents else -p.amount_cents end), 0)::bigint as net_paid_cents
  from payments p where p.clinic_id = q.clinic_id and p.quote_id = q.id
) np
left join lateral (
  select p.method, p.installments from payments p
  where p.clinic_id = q.clinic_id and p.quote_id = q.id and p.kind = 'payment'
  order by p.paid_at desc, p.created_at desc, p.id
  limit 1
) lp on true
where q.clinic_id = @clinic_id and q.status = 'accepted'
  and (sqlc.narg('dentist_id')::uuid is null or q.dentist_id = sqlc.narg('dentist_id')::uuid)
  and (@name_pattern::text = '' or immutable_unaccent(lower(pt.full_name)) like immutable_unaccent(lower(@name_pattern::text))
    or q.number = sqlc.narg('quote_number')::int)
  and (np.net_paid_cents < q.total_cents or exists (
    select 1 from quote_installments m
    where m.clinic_id = q.clinic_id and m.quote_id = q.id
      and m.due_date >= @month_start::date and m.due_date < @month_end::date)
    or exists (
    select 1 from payments x
    where x.clinic_id = q.clinic_id and x.quote_id = q.id
      and x.paid_at >= @month_start::date and x.paid_at < @month_end::date))
order by q.id, qi.number;

-- name: ListReceivableQuoteBalances :many
-- Orçamentos aceitos sem parcelas: uma linha com vencimento na data do aceite
-- (dia local da clínica).
select
  q.id as quote_id, q.patient_id, pt.full_name as patient_name, q.number as quote_number, q.total_cents,
  np.net_paid_cents, d.accepted_on, coalesce(lp.method, '')::text as last_method, lp.installments as last_installments
from quotes q
join patients pt on pt.id = q.patient_id and pt.clinic_id = q.clinic_id
cross join lateral (
  select coalesce(sum(case p.kind when 'payment' then p.amount_cents else -p.amount_cents end), 0)::bigint as net_paid_cents
  from payments p where p.clinic_id = q.clinic_id and p.quote_id = q.id
) np
cross join lateral (
  select (coalesce(q.decided_at, q.created_at) at time zone 'America/Sao_Paulo')::date as accepted_on
) d
left join lateral (
  select p.method, p.installments from payments p
  where p.clinic_id = q.clinic_id and p.quote_id = q.id and p.kind = 'payment'
  order by p.paid_at desc, p.created_at desc, p.id
  limit 1
) lp on true
where q.clinic_id = @clinic_id and q.status = 'accepted' and q.total_cents > 0
  and not exists (select 1 from quote_installments x where x.clinic_id = q.clinic_id and x.quote_id = q.id)
  and (sqlc.narg('dentist_id')::uuid is null or q.dentist_id = sqlc.narg('dentist_id')::uuid)
  and (@name_pattern::text = '' or immutable_unaccent(lower(pt.full_name)) like immutable_unaccent(lower(@name_pattern::text))
    or q.number = sqlc.narg('quote_number')::int)
  and (np.net_paid_cents < q.total_cents or (d.accepted_on >= @month_start::date and d.accepted_on < @month_end::date)
    or exists (
    select 1 from payments x
    where x.clinic_id = q.clinic_id and x.quote_id = q.id
      and x.paid_at >= @month_start::date and x.paid_at < @month_end::date))
order by q.id;

-- name: ListReceivableVisitCharges :many
-- Cobranças de visita em aberto, e as pagas com data de cobrança no mês ou
-- com lançamento do livro no mês. O valor é o da cobrança já com o desconto.
-- O dentista é o da consulta.
select
  vc.id as charge_id, vc.patient_id, pt.full_name as patient_name, tp.number as plan_number,
  pr.name as procedure_name, vc.charge_date, (vc.amount_cents - vc.discount_cents)::bigint as amount_cents,
  np.net_paid_cents, coalesce(lp.method, '')::text as last_method, lp.installments as last_installments
from visit_charges vc
join patients pt on pt.id = vc.patient_id and pt.clinic_id = vc.clinic_id
join procedures pr on pr.id = vc.procedure_id and pr.clinic_id = vc.clinic_id
join appointments a on a.id = vc.appointment_id and a.clinic_id = vc.clinic_id
left join treatment_plans tp on tp.id = vc.plan_id and tp.clinic_id = vc.clinic_id
cross join lateral (
  select coalesce(sum(case p.kind when 'payment' then p.amount_cents else -p.amount_cents end), 0)::bigint as net_paid_cents
  from payments p where p.clinic_id = vc.clinic_id and p.visit_charge_id = vc.id
) np
left join lateral (
  select p.method, p.installments from payments p
  where p.clinic_id = vc.clinic_id and p.visit_charge_id = vc.id and p.kind = 'payment'
  order by p.paid_at desc, p.created_at desc, p.id
  limit 1
) lp on true
where vc.clinic_id = @clinic_id
  and (vc.status = 'open' or (vc.status = 'paid' and (
    (vc.charge_date >= @month_start::date and vc.charge_date < @month_end::date)
    or exists (
      select 1 from payments x
      where x.clinic_id = vc.clinic_id and x.visit_charge_id = vc.id
        and x.paid_at >= @month_start::date and x.paid_at < @month_end::date))))
  and (sqlc.narg('dentist_id')::uuid is null or a.dentist_id = sqlc.narg('dentist_id')::uuid)
  and (@name_pattern::text = '' or immutable_unaccent(lower(pt.full_name)) like immutable_unaccent(lower(@name_pattern::text)))
order by vc.id;

-- name: ListReceivableLedger :many
-- Pagamentos (+) e estornos (-) dos orçamentos e das cobranças de visita
-- dados, na ordem em que o líquido pago evolui (dia, depois criação). Dá o dia
-- em que cada conta foi quitada.
select
  p.quote_id, p.visit_charge_id, p.paid_at,
  (case p.kind when 'payment' then p.amount_cents else -p.amount_cents end)::bigint as signed_cents
from payments p
where p.clinic_id = @clinic_id
  and (p.quote_id = any(@quote_ids::uuid[]) or p.visit_charge_id = any(@charge_ids::uuid[]))
order by p.paid_at, p.created_at, p.id;

-- name: SumReceivedInMonth :one
-- O que entrou no mês pelo dia do pagamento: pagamentos menos estornos de toda
-- a clínica, de qualquer orçamento ou cobrança. Mesma regra do relatório de
-- recebimentos (ReceivedByDayMethod), então os dois fecham no mesmo mês.
select coalesce(sum(case kind when 'payment' then amount_cents else -amount_cents end), 0)::bigint as net_cents
from payments
where clinic_id = @clinic_id and paid_at >= @month_start::date and paid_at < @month_end::date;
