-- +goose Up
-- Sessão feita de um item do plano, registrada a partir de uma consulta. A
-- nota clínica continua na nota da visita (visit_notes).
create table treatment_plan_sessions (
  id             uuid primary key default gen_random_uuid(),
  clinic_id      uuid not null references clinics (id),
  item_id        uuid not null,
  appointment_id uuid not null,
  performed_by   uuid not null references users (id),
  performed_at   timestamptz not null default now(),
  created_at     timestamptz not null default now(),
  foreign key (clinic_id, item_id) references treatment_plan_items (clinic_id, id),
  foreign key (clinic_id, appointment_id) references appointments (clinic_id, id),
  -- o mesmo item não se repete na mesma consulta
  unique (clinic_id, item_id, appointment_id),
  unique (clinic_id, id)
);

create index treatment_plan_sessions_clinic_id_appointment_id_idx on treatment_plan_sessions (clinic_id, appointment_id);

-- +goose Down
drop table treatment_plan_sessions;
