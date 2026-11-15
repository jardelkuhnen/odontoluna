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
