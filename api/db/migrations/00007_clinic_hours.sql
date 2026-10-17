-- +goose Up
-- Intervalo de horários do dia; o Postgres não traz um pronto.
create type timerange as range (subtype = time);

-- Faixas semanais de funcionamento, no horário local da clínica
-- (America/Sao_Paulo). weekday segue time.Weekday e extract(dow):
-- 0 = domingo. Um dia pode ter várias faixas (ex.: 08–12 e 13–18). A
-- não sobreposição é verificada pelo service, que troca a semana inteira
-- numa transação com a clínica travada e devolve o erro por campo; a
-- constraint clinic_hours_no_overlap é a defesa no banco (a extensão
-- btree_gist vem da 00006_appointments). Como a semana é apagada e
-- regravada a cada troca, created_at e updated_at são sempre iguais e
-- marcam a última vez que a semana foi salva (AGENTS.md §9 exige os dois).
create table clinic_hours (
  id         uuid primary key default gen_random_uuid(),
  clinic_id  uuid not null references clinics (id),
  weekday    smallint not null check (weekday between 0 and 6),
  opens_at   time not null,
  closes_at  time not null check (closes_at > opens_at),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  -- faixas do mesmo dia não se sobrepõem; '[)' deixa encostar (08–12, 12–13)
  constraint clinic_hours_no_overlap exclude using gist (
    clinic_id with =, weekday with =, timerange(opens_at, closes_at, '[)') with &&
  )
);

create index clinic_hours_clinic_id_weekday_idx on clinic_hours (clinic_id, weekday, opens_at);

-- +goose Down
drop table clinic_hours;
drop type timerange;
