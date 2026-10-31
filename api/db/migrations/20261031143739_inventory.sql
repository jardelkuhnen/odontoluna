-- +goose Up
-- Estoque de materiais da clínica. O estoque é só aviso: o saldo pode ficar
-- negativo e nunca trava a consulta. Quantidades aceitam fração (ml, g).
create table materials (
  id         uuid primary key default gen_random_uuid(),
  clinic_id  uuid not null references clinics (id),
  name       text not null check (btrim(name) <> ''),
  unit       text not null check (unit in ('un', 'box', 'ml', 'g', 'pair')),
  min_stock  numeric(12, 3) not null default 0 check (min_stock >= 0),
  active     boolean not null default true,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  unique (clinic_id, id)
);

create unique index materials_clinic_id_name_key on materials (clinic_id, lower(name));

-- Ficha técnica: quanto de cada material um procedimento consome por execução.
create table procedure_materials (
  clinic_id    uuid not null references clinics (id),
  procedure_id uuid not null references procedures (id),
  material_id  uuid not null,
  quantity     numeric(12, 3) not null check (quantity > 0),
  primary key (procedure_id, material_id),
  foreign key (clinic_id, material_id) references materials (clinic_id, id)
);

create index procedure_materials_clinic_id_material_id_idx on procedure_materials (clinic_id, material_id);

-- Histórico de movimentações. Quantidade com sinal: entrada positiva, baixa
-- negativa. Só aceita inclusão (gatilho abaixo); corrigir é lançar outra.
create table stock_movements (
  id              uuid primary key default gen_random_uuid(),
  clinic_id       uuid not null references clinics (id),
  material_id     uuid not null,
  kind            text not null check (kind in ('purchase', 'consumption', 'consumption_reversal', 'adjustment')),
  quantity        numeric(12, 3) not null check (quantity <> 0),
  -- custo por unidade em centavos; só na compra, guardado sem uso por enquanto
  unit_cost_cents bigint check (unit_cost_cents >= 0),
  reason          text,
  appointment_id  uuid,
  created_by      uuid not null references users (id),
  created_at      timestamptz not null default clock_timestamp(),
  foreign key (clinic_id, material_id) references materials (clinic_id, id),
  foreign key (clinic_id, appointment_id) references appointments (clinic_id, id),
  check (unit_cost_cents is null or kind = 'purchase'),
  check (
    (kind = 'purchase' and quantity > 0 and appointment_id is null)
    or (kind = 'consumption' and quantity < 0 and appointment_id is not null)
    or (kind = 'consumption_reversal' and quantity > 0 and appointment_id is not null)
    or (kind = 'adjustment' and appointment_id is null and btrim(coalesce(reason, '')) <> '')
  )
);

create index stock_movements_clinic_id_material_id_idx on stock_movements (clinic_id, material_id, created_at desc);
create index stock_movements_clinic_id_appointment_id_idx on stock_movements (clinic_id, appointment_id)
  where appointment_id is not null;

-- +goose StatementBegin
create function stock_movements_immutable() returns trigger language plpgsql as $$
begin
  raise exception 'stock_movements are append-only' using errcode = 'restrict_violation';
end;
$$;
-- +goose StatementEnd

create trigger stock_movements_no_change before update or delete on stock_movements
  for each row execute function stock_movements_immutable();

-- Saldo por material. below_min: material ativo no mínimo ou abaixo dele; com
-- mínimo 0 só avisa quando o saldo fica negativo.
create view material_balances as
select
  m.id, m.clinic_id, m.name, m.unit, m.min_stock, m.active, m.created_at, m.updated_at,
  coalesce(sum(s.quantity), 0)::numeric(12, 3) as balance,
  (m.active
    and coalesce(sum(s.quantity), 0) <= m.min_stock
    and (m.min_stock > 0 or coalesce(sum(s.quantity), 0) < 0)) as below_min
from materials m
left join stock_movements s on s.clinic_id = m.clinic_id and s.material_id = m.id
group by m.id;

-- +goose Down
drop view material_balances;
drop table stock_movements;
drop function stock_movements_immutable();
drop table procedure_materials;
drop table materials;
