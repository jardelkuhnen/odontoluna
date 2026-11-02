//go:build integration

package bench

// SQL do dataset. Direto no banco (generate_series) porque semear 50 mil
// consultas pela API levaria minutos; as regras que o seed pula (conflito de
// horário, saldo) são garantidas por construção e pelos checks e exclusões
// do próprio schema, que rejeitam dado inconsistente.

// $1 clínica, $2 quantidade.
const sqlRooms = `
insert into rooms (clinic_id, name, color, position)
select $1, 'Sala ' || i, '#336699', i from generate_series(1, $2::int) i`

// $1 clínica, $2 quantidade. Nomes com acento exercitam a busca com unaccent.
const sqlPatients = `
insert into patients (clinic_id, full_name, cpf, birth_date, sex, phone, email, city, state)
select $1,
  (array['João','Maria','José','Ana','Luíza','Paulo','Beatriz','Carlos','Fernanda','Renata'])[1 + i % 10]
    || ' ' || (array['Silva','Souza','Oliveira','Santos','Pereira','Costa','Almeida','Lima','Gomes','Ribeiro'])[1 + (i / 10) % 10]
    || ' ' || i,
  lpad(i::text, 11, '0'),
  date '1950-01-01' + (i * 37 % 25000),
  (array['female','male','other'])[1 + i % 3],
  '55119' || lpad(i::text, 8, '0'),
  'paciente' || i || '@example.com',
  'São Paulo', 'SP'
from generate_series(1, $2::int) i`

// $1 clínica, $2 usuário. Catálogo de 20 procedimentos com ficha técnica de
// 2 materiais cada, e estoque inicial para a baixa da conclusão.
const sqlCategory = `insert into procedure_categories (clinic_id, name) values ($1, 'Geral')`

const sqlProcedures = `insert into procedures (clinic_id, category_id, code, name, price_cents, duration_minutes)
select $1, (select id from procedure_categories where clinic_id = $1), 'P' || lpad(i::text, 2, '0'),
  'Procedimento ' || i, 5000 + i * 2500, 30
from generate_series(1, 20) i`

const sqlMaterials = `insert into materials (clinic_id, name, unit, min_stock)
select $1, 'Material ' || i, 'un', 10 from generate_series(1, 10) i`

const sqlTechSheet = `insert into procedure_materials (clinic_id, procedure_id, material_id, quantity)
select $1, p.id, m.id, 1
from (select id, row_number() over (order by code) n from procedures where clinic_id = $1) p
join (select id, row_number() over (order by name) n from materials where clinic_id = $1) m
  on m.n in (1 + p.n % 10, 1 + (p.n + 4) % 10)`

const sqlStock = `insert into stock_movements (clinic_id, material_id, kind, quantity, created_by)
select $1, id, 'purchase', 1000000, $2 from materials where clinic_id = $1`

// $1 clínica, $2 dentistas, $3 salas, $4 pacientes, $5 quantidade. A cada
// 30 min há uma consulta por dentista (e sala), 20 por dia, sem sobreposição;
// as anteriores a 2026-09-01 estão concluídas, as demais agendadas.
const sqlAppointments = `
insert into appointments (clinic_id, patient_id, dentist_id, room_id, starts_at, ends_at, status)
select $1,
  ($4::uuid[])[1 + (i * 7919) % cardinality($4::uuid[])],
  ($2::uuid[])[1 + i % cardinality($2::uuid[])],
  ($3::uuid[])[1 + i % cardinality($3::uuid[])],
  s, s + interval '30 minutes',
  case when s < timestamptz '2026-09-01 00:00+00' then 'completed' else 'scheduled' end
from generate_series(0, $5::int - 1) i,
  lateral (select timestamptz '2026-01-05 11:00+00'
    + (i / cardinality($2::uuid[]) / 20) * interval '1 day'
    + (i / cardinality($2::uuid[]) % 20) * interval '30 minutes' as s) x`

// $1 clínica, $2 usuário (dentista no primeiro passo). Histórico de 1 em cada 5 consultas
// concluídas: procedimento feito, cobrança paga e baixa de estoque.
const sqlHistoryProcedures = `insert into appointment_procedures (clinic_id, appointment_id, procedure_id, quantity, created_by)
select $1, d.id, p.id, 1, $2
from (select id, row_number() over (order by starts_at, id) rn from appointments
      where clinic_id = $1 and status = 'completed') d
join (select id, row_number() over (order by code) rp from procedures where clinic_id = $1) p
  on p.rp = 1 + d.rn % 20
where d.rn % 5 = 0`

const sqlHistoryCharges = `insert into visit_charges (clinic_id, patient_id, appointment_id, procedure_id, kind, amount_cents, charge_date, status)
select $1, a.patient_id, a.id, ap.procedure_id, 'procedure', pr.price_cents, a.starts_at::date, 'paid'
from appointment_procedures ap
join appointments a on a.clinic_id = ap.clinic_id and a.id = ap.appointment_id
join procedures pr on pr.id = ap.procedure_id
where ap.clinic_id = $1`

const sqlHistoryStock = `insert into stock_movements (clinic_id, material_id, kind, quantity, appointment_id, created_by)
select $1, pm.material_id, 'consumption', -pm.quantity, ap.appointment_id, $2
from appointment_procedures ap
join procedure_materials pm on pm.clinic_id = ap.clinic_id and pm.procedure_id = ap.procedure_id
where ap.clinic_id = $1`

// $1 clínica, $2 dentistas, $3 pacientes, $4 quantidade. Orçamentos aceitos de 2 itens, numerados de 1 a $4.
const sqlQuotes = `
with pr as (
  select id, price_cents, row_number() over (order by code) rp from procedures where clinic_id = $1
), q as (
  select i, 1 + i % 20 a, 1 + (i + 7) % 20 b from generate_series(1, $4::int) i
), ins as (
  insert into quotes (clinic_id, patient_id, dentist_id, number, status, subtotal_cents, discount_cents,
    total_cents, presented_at, decided_at, created_at)
  select $1,
    ($3::uuid[])[1 + (q.i * 104729) % cardinality($3::uuid[])],
    ($2::uuid[])[1 + q.i % cardinality($2::uuid[])],
    q.i, 'accepted', pa.price_cents + pb.price_cents, 0, pa.price_cents + pb.price_cents, t.ts, t.ts, t.ts
  from q join pr pa on pa.rp = q.a join pr pb on pb.rp = q.b,
    lateral (select timestamptz '2026-01-05 12:00+00' + (q.i % 300) * interval '1 day' as ts) t
  returning id, number
)
insert into quote_items (clinic_id, quote_id, procedure_id, description, quantity, unit_price_cents,
  discount_cents, total_cents, position)
select $1, ins.id, pr.id, 'Item', 1, pr.price_cents, 0, pr.price_cents, k.pos
from ins
join q on q.i = ins.number
cross join lateral (values (0, q.a), (1, q.b)) k(pos, rp)
join pr on pr.rp = k.rp`

// $1 clínica, $2 usuário. Metade do total pago à vista em dia e forma
// variados; o orçamento de número múltiplo de 10 é quitado; os de número
// 25 mod 50 têm estorno parcial. Os demais ficam com saldo devedor, para o
// benchmark de pagamento.
const sqlPaymentsFirst = `insert into payments (clinic_id, patient_id, quote_id, kind, method, amount_cents, paid_at, created_by)
select clinic_id, patient_id, id, 'payment',
  (array['pix','cash','debit_card','boleto','bank_transfer'])[1 + number % 5],
  total_cents / 2, date '2026-01-05' + number % 300, $2
from quotes where clinic_id = $1`

const sqlPaymentsRest = `insert into payments (clinic_id, patient_id, quote_id, kind, method, amount_cents, paid_at, created_by)
select clinic_id, patient_id, id, 'payment', 'pix', total_cents - total_cents / 2,
  date '2026-01-06' + number % 300, $2
from quotes where clinic_id = $1 and number % 10 = 0`

const sqlRefunds = `insert into payments (clinic_id, patient_id, quote_id, kind, method, amount_cents, paid_at, refund_of_id, reason, created_by)
select p.clinic_id, p.patient_id, p.quote_id, 'refund', p.method, 1000, p.paid_at + 1, p.id, 'Estorno parcial', $2
from payments p
join quotes q on q.clinic_id = p.clinic_id and q.id = p.quote_id
where p.clinic_id = $1 and p.kind = 'payment' and q.number % 50 = 25`
