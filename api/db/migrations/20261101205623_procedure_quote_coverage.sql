-- +goose Up
-- Procedimento de consulta avulsa coberto por um item de orçamento aceito do
-- paciente: a linha guarda o item que a cobre por inteiro (uma linha que
-- passa do saldo é dividida em linhas), e o saldo do item é a quantidade dele
-- menos o que as consultas concluídas já consumiram. Linha de plano
-- (plan_item_id) é coberta pelo orçamento do plano, nunca por este vínculo.
alter table quote_items add unique (clinic_id, id);

alter table appointment_procedures
  add column quote_item_id uuid,
  add foreign key (clinic_id, quote_item_id) references quote_items (clinic_id, id),
  add check (plan_item_id is null or quote_item_id is null);

create index appointment_procedures_clinic_id_quote_item_id_idx on appointment_procedures (clinic_id, quote_item_id)
  where quote_item_id is not null;

-- +goose Down
drop index appointment_procedures_clinic_id_quote_item_id_idx;
alter table appointment_procedures drop column quote_item_id;
alter table quote_items drop constraint quote_items_clinic_id_id_key;
