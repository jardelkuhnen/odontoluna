-- +goose Up
-- Cobrança de procedimento registrado em consulta avulsa (fora de plano):
-- nasce ao concluir a consulta, pelo preço do catálogo. A de manutenção segue
-- ligada ao plano, ao item e à sessão; a avulsa só ao procedimento.
alter table visit_charges
  alter column plan_id drop not null,
  alter column item_id drop not null,
  add column procedure_id uuid references procedures (id),
  add column kind text not null default 'maintenance' check (kind in ('maintenance', 'procedure'));

update visit_charges vc set procedure_id = it.procedure_id
from treatment_plan_items it
where it.id = vc.item_id and it.clinic_id = vc.clinic_id;

alter table visit_charges
  alter column procedure_id set not null,
  alter column kind drop default,
  add check ((kind = 'maintenance') = (plan_id is not null and item_id is not null)),
  add check ((plan_id is null) = (item_id is null) and (kind = 'maintenance' or session_id is null));

-- +goose Down
-- As cobranças avulsas não cabem no esquema antigo (plano e item obrigatórios).
alter table payments disable trigger payments_no_change;
delete from payments where visit_charge_id in (select id from visit_charges where kind = 'procedure') and refund_of_id is not null;
delete from payments where visit_charge_id in (select id from visit_charges where kind = 'procedure');
alter table payments enable trigger payments_no_change;
delete from visit_charges where kind = 'procedure';
alter table visit_charges
  drop column kind,
  drop column procedure_id,
  alter column plan_id set not null,
  alter column item_id set not null;
