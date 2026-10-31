-- Leituras do orçamento usam a view quote_details (orçamento + nomes do
-- paciente e do dentista); gravações usam a tabela.

-- name: LockQuoteNumbering :exec
-- Serializa a criação de orçamentos da clínica: sem isso duas transações
-- calculariam o mesmo número.
select id from clinics where id = @clinic_id for update;

-- name: CreateQuote :one
insert into quotes (
  clinic_id, patient_id, dentist_id, plan_id, number, subtotal_cents, discount_cents,
  total_cents, valid_until, notes
) values (
  @clinic_id, @patient_id, @dentist_id, @plan_id,
  (select coalesce(max(number), 0) + 1 from quotes where clinic_id = @clinic_id),
  @subtotal_cents, @discount_cents, @total_cents, @valid_until, @notes
)
returning id;

-- name: LockQuote :one
-- Trava o orçamento até o fim da transação e devolve o estado atual.
select * from quotes
where id = @id and clinic_id = @clinic_id
for update;

-- name: UpdateQuoteDraft :exec
update quotes set
  patient_id = @patient_id, dentist_id = @dentist_id, subtotal_cents = @subtotal_cents,
  discount_cents = @discount_cents, total_cents = @total_cents, valid_until = @valid_until,
  notes = @notes, updated_at = now()
where id = @id and clinic_id = @clinic_id;

-- name: SetQuoteStatus :exec
update quotes set
  status = @status, presented_at = @presented_at, decided_at = @decided_at,
  rejection_reason = @rejection_reason, updated_at = now()
where id = @id and clinic_id = @clinic_id;

-- name: GetQuote :one
select * from quote_details
where id = @id and clinic_id = @clinic_id;

-- ListQuotes e CountQuotes têm os mesmos filtros (mantenha iguais).

-- name: ListQuotes :many
select * from quote_details
where clinic_id = @clinic_id
  and (sqlc.narg(patient_id)::uuid is null or patient_id = sqlc.narg(patient_id)::uuid)
  and (sqlc.narg(status)::text is null or status = sqlc.narg(status)::text)
order by number desc
limit @page_limit offset @page_offset;

-- name: CountQuotes :one
select count(*) from quote_details
where clinic_id = @clinic_id
  and (sqlc.narg(patient_id)::uuid is null or patient_id = sqlc.narg(patient_id)::uuid)
  and (sqlc.narg(status)::text is null or status = sqlc.narg(status)::text);

-- name: InsertQuoteItem :exec
insert into quote_items (
  clinic_id, quote_id, procedure_id, plan_item_id, informational, description, tooth, quantity,
  unit_price_cents, discount_cents, total_cents, position
) values (
  @clinic_id, @quote_id, @procedure_id, @plan_item_id, @informational, @description, @tooth, @quantity,
  @unit_price_cents, @discount_cents, @total_cents, @position
);

-- name: DeleteQuoteItems :exec
delete from quote_items where clinic_id = @clinic_id and quote_id = @quote_id;

-- name: ListQuoteItems :many
select * from quote_items
where clinic_id = @clinic_id and quote_id = @quote_id
order by position;

-- name: LockOpenPlanQuote :one
-- Orçamento em rascunho ou apresentado do plano (há no máximo um), travado
-- até o fim da transação.
select * from quotes
where clinic_id = @clinic_id and plan_id = @plan_id and status in ('draft', 'presented')
for update;

-- name: DeleteQuote :exec
delete from quotes where id = @id and clinic_id = @clinic_id;
