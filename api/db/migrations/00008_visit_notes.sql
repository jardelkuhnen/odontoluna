-- +goose Up
create table visit_notes (
  id             uuid primary key default gen_random_uuid(),
  clinic_id      uuid not null references clinics (id),
  appointment_id uuid not null references appointments (id),
  -- quem gravou a última versão
  author_id      uuid not null references users (id),
  body           text not null check (btrim(body) <> ''),
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  -- Uma nota por consulta. A consulta é de uma só clínica, então equivale a
  -- appointment_id único; com clinic_id na frente serve também de índice
  -- por clínica e de alvo do upsert.
  unique (clinic_id, appointment_id)
);

-- Nota com os dados que a ficha do paciente exibe; leituras do domínio usam
-- esta view, gravações usam a tabela.
create view visit_note_details as
select n.*, a.patient_id, a.starts_at as appointment_starts_at, u.name as author_name
from visit_notes n
join appointments a on a.id = n.appointment_id and a.clinic_id = n.clinic_id
join users u on u.id = n.author_id and u.clinic_id = n.clinic_id;

-- +goose Down
drop view visit_note_details;
drop table visit_notes;
