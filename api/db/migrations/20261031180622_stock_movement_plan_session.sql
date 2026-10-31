-- +goose Up
-- Qual sessão do plano gerou a baixa (ou o estorno): desfazer a sessão estorna
-- só o que ela mesma baixou. Sem chave estrangeira: a sessão desfeita some, o
-- histórico do estoque fica.
alter table stock_movements add column plan_session_id uuid;

create index stock_movements_clinic_id_plan_session_id_idx on stock_movements (clinic_id, plan_session_id)
  where plan_session_id is not null;

-- +goose Down
drop index stock_movements_clinic_id_plan_session_id_idx;
alter table stock_movements drop column plan_session_id;
