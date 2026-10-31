-- name: ReceivedByDayMethod :many
-- Recebido e estornado por dia e forma de pagamento. paid_at já é a data
-- local da clínica (o estorno herda a forma de pagamento do pagamento), então
-- o agrupamento por dia não depende de fuso aqui. Intervalo inclusivo.
select
  paid_at,
  method,
  coalesce(sum(amount_cents) filter (where kind = 'payment'), 0)::bigint as received_cents,
  coalesce(sum(amount_cents) filter (where kind = 'refund'), 0)::bigint as refunded_cents
from payments
where clinic_id = @clinic_id and paid_at between @from_date and @to_date
group by paid_at, method
order by paid_at, method;
