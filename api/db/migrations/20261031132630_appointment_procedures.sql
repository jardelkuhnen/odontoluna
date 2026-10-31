-- +goose Up
-- Fonte única do que foi feito na consulta. Linha com plan_item_id vem do
-- registro de sessão do plano (e some ao desfazer a sessão); linha sem ele é
-- lançada à mão. A baixa de estoque fica para a JBK-81.
create table appointment_procedures (
  id             uuid primary key default gen_random_uuid(),
  clinic_id      uuid not null references clinics (id),
  appointment_id uuid not null,
  procedure_id   uuid not null references procedures (id),
  plan_item_id   uuid,
  quantity       numeric(10, 2) not null check (quantity > 0),
  created_by     uuid not null references users (id),
  -- clock_timestamp: linhas gravadas na mesma transação mantêm a ordem de inserção
  created_at     timestamptz not null default clock_timestamp(),
  foreign key (clinic_id, appointment_id) references appointments (clinic_id, id),
  foreign key (clinic_id, plan_item_id) references treatment_plan_items (clinic_id, id)
);

create index appointment_procedures_clinic_id_appointment_id_idx on appointment_procedures (clinic_id, appointment_id);

-- +goose Down
drop table appointment_procedures;
