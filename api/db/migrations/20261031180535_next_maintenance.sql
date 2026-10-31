-- +goose Up
-- Próxima manutenção: a consulta marcada ao concluir a anterior fica ligada ao
-- plano. Sem série recorrente: só a próxima existe, uma por vez.
alter table treatment_plans
  add column maintenance_interval_days integer not null default 30
    check (maintenance_interval_days between 1 and 365);

alter table appointments
  add column treatment_plan_id uuid,
  add column maintenance boolean not null default false,
  add foreign key (clinic_id, treatment_plan_id) references treatment_plans (clinic_id, id),
  -- só a consulta de manutenção é ligada a um plano (e vice-versa)
  add check (maintenance = (treatment_plan_id is not null));

create index appointments_clinic_id_treatment_plan_id_idx on appointments (clinic_id, treatment_plan_id);

-- No máximo uma manutenção em aberto por plano, inclusive entre gravações
-- simultâneas. Concluída, cancelada ou com falta libera a próxima.
create unique index appointments_open_maintenance_idx on appointments (clinic_id, treatment_plan_id)
  where maintenance and status in ('scheduled', 'confirmed', 'checked_in', 'in_treatment');

-- A manutenção agendada ao concluir a consulta pode cair no horário de outra
-- do mesmo dentista: a recepção é avisada, mas a gravação não é barrada. Por
-- isso a manutenção sai da restrição do dentista; a da sala continua valendo
-- para todas.
alter table appointments drop constraint appointments_dentist_overlap;
alter table appointments add constraint appointments_dentist_overlap exclude using gist (
  clinic_id with =, dentist_id with =, tstzrange(starts_at, ends_at) with &&
) where (status <> 'cancelled' and not maintenance);

-- appointment_details é `select a.*`: recriada para incluir as colunas novas.
drop view appointment_details;
create view appointment_details as
select a.*, p.full_name as patient_name, u.name as dentist_name, r.name as room_name
from appointments a
join patients p on p.id = a.patient_id and p.clinic_id = a.clinic_id
join users u on u.id = a.dentist_id and u.clinic_id = a.clinic_id
join rooms r on r.id = a.room_id and r.clinic_id = a.clinic_id;

-- +goose Down
drop view appointment_details;
-- uma manutenção sobreposta já gravada impediria a restrição antiga
update appointments set status = 'cancelled', cancellation_reason = 'Migração desfeita'
where maintenance and status in ('scheduled', 'confirmed', 'checked_in', 'in_treatment');
alter table appointments drop constraint appointments_dentist_overlap;
alter table appointments add constraint appointments_dentist_overlap exclude using gist (
  clinic_id with =, dentist_id with =, tstzrange(starts_at, ends_at) with &&
) where (status <> 'cancelled');
drop index appointments_open_maintenance_idx;
drop index appointments_clinic_id_treatment_plan_id_idx;
alter table appointments drop column maintenance, drop column treatment_plan_id;
alter table treatment_plans drop column maintenance_interval_days;
create view appointment_details as
select a.*, p.full_name as patient_name, u.name as dentist_name, r.name as room_name
from appointments a
join patients p on p.id = a.patient_id and p.clinic_id = a.clinic_id
join users u on u.id = a.dentist_id and u.clinic_id = a.clinic_id
join rooms r on r.id = a.room_id and r.clinic_id = a.clinic_id;
