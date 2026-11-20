import { describe, expect, it } from 'vitest'
import type { Occupancy, OccupancyHeatmap, RevenueByMonth } from '~/types/api'
import {
  busiestSlots, dayRanking, emptiestSlots, hasHeatmap, heatBin, heatmapTable, slotLabel, toHeatGrid,
  errorMessageOf, chartState, occupancyHeadline, occupancySparkLabel, revenueSparkLabel,
  axisScale, compactMoney, dayMonth, deltaPercent, formatMinutes, formatPct, formatSignedPercent, hasCapacity, hasRevenue,
  monthDelta, monthLong, occupancyPct, refundCents, revenueTable, roomsTable, toChartMonths, toChartWeeks, weekdayName, weeksTable
} from '~/utils/charts'

// Intl usa espaço não separável entre "R$" e o valor.
const nbsp = (s: string) => s.replace(/ /g, '\u00a0')

const totals = (received: number, refunded: number) => ({ received_cents: received, refunded_cents: refunded, net_cents: received - refunded })

const revenue: RevenueByMonth = {
  through: '2026-11-20',
  months: [
    { month: '2026-09', ...totals(5_350_000, 110_000), partial: false },
    { month: '2026-10', ...totals(6_270_000, 150_000), partial: false },
    { month: '2026-11', ...totals(4_470_000, 90_000), partial: true }
  ],
  comparison: { month: '2026-10', through_day: 20, net_cents: 3_940_000 }
}

describe('deltaPercent', () => {
  it.each([
    [110, 100, 10],
    [90, 100, -10],
    [100, 100, 0],
    [0, 100, -100]
  ])('%i sobre %i dá %f%%', (cur, prev, want) => {
    expect(deltaPercent(cur, prev)).toBeCloseTo(want)
  })
  it.each([[100, 0], [100, -5]])('sem base de comparação (%i sobre %i)', (cur, prev) => {
    expect(deltaPercent(cur, prev)).toBeNull()
  })
})

describe('formatSignedPercent', () => {
  it.each([
    [11.2, '+11,2%'],
    [-4.9, '−4,9%'],
    [0, '0,0%'],
    [0.04, '0,0%'],
    [-0.04, '0,0%'],
    [0.05, '+0,1%'],
    [-100, '−100,0%'],
    [1234.56, '+1.234,6%']
  ])('formata %f como %s', (value, want) => {
    expect(formatSignedPercent(value)).toBe(want)
  })
  it('aceita outra unidade', () => {
    expect(formatSignedPercent(-4.9, ' p.p.')).toBe('−4,9 p.p.')
  })
})

describe('occupancyPct e formatPct', () => {
  it('divide ocupado por funcionamento', () => {
    expect(occupancyPct(79, 108)).toBeCloseTo(73.148, 2)
    expect(occupancyPct(0, 100)).toBe(0)
    expect(occupancyPct(100, 100)).toBe(100)
  })
  it.each([[0], [-10]])('sem funcionamento (capacidade %i) dá 0', (capacity) => {
    expect(occupancyPct(50, capacity)).toBe(0)
  })
  it('arredonda para inteiro', () => {
    expect(formatPct(73.4)).toBe('73%')
    expect(formatPct(73.5)).toBe('74%')
    expect(formatPct(0)).toBe('0%')
  })
})

describe('axisScale', () => {
  it.each([
    [6_270_000, 8_000_000, [0, 2_000_000, 4_000_000, 6_000_000, 8_000_000]],
    [556_050, 600_000, [0, 200_000, 400_000, 600_000]],
    [1_900_000, 2_000_000, [0, 500_000, 1_000_000, 1_500_000, 2_000_000]],
    [400_000, 400_000, [0, 100_000, 200_000, 300_000, 400_000]],
    [400_001, 600_000, [0, 200_000, 400_000, 600_000]],
    [30_000, 30_000, [0, 10_000, 20_000, 30_000]],
    [1, 1_000, [0, 1_000]],
    [0, 100_000, [0, 100_000]],
    [-500, 100_000, [0, 100_000]]
  ])('máximo %i: topo %i', (maxCents, max, ticks) => {
    expect(axisScale(maxCents)).toEqual({ max, ticks })
  })
  it('nunca passa de 5 marcas e sempre cobre o máximo', () => {
    for (const v of [1, 999, 12_345, 99_999, 100_000, 777_777, 5_000_001, 123_456_789]) {
      const { max, ticks } = axisScale(v)
      expect(max).toBeGreaterThanOrEqual(v)
      expect(ticks.length).toBeLessThanOrEqual(5)
      expect(ticks.at(-1)).toBe(max)
    }
  })
})

describe('refundCents', () => {
  it('mostra o estorno como valor negativo', () => {
    expect(refundCents(5000)).toBe(-5000)
  })
  it('zero continua zero, sem -0', () => {
    expect(Object.is(refundCents(0), 0)).toBe(true)
  })
})

describe('formatMinutes', () => {
  it.each([
    [0, '0 min'],
    [45, '45 min'],
    [60, '1 h'],
    [90, '1 h 30 min'],
    [5880, '98 h'],
    [2965, '49 h 25 min']
  ])('%i minutos viram %s', (minutes, want) => {
    expect(formatMinutes(minutes)).toBe(want)
  })
})

describe('compactMoney', () => {
  it.each([
    [0, 'R$ 0'],
    [2_000_000, 'R$ 20 mil'],
    [4_380_000, 'R$ 43,8 mil'],
    [100_000, 'R$ 1 mil'],
    [99_900, 'R$ 999,00'],
    [-4_380_000, 'R$ -43,8 mil']
  ])('%i centavos viram %s', (cents, want) => {
    expect(compactMoney(cents)).toBe(nbsp(want))
  })
})

describe('datas', () => {
  it('monthLong', () => {
    expect(monthLong('2026-11')).toBe('novembro/2026')
    expect(monthLong('2026-01')).toBe('janeiro/2026')
    expect(monthLong('2026-12')).toBe('dezembro/2026')
  })
  it('dayMonth', () => {
    expect(dayMonth('2026-11-20')).toBe('20/11')
    expect(dayMonth('2026-01-05')).toBe('05/01')
  })
  it('weekdayName', () => {
    expect(weekdayName('2026-11-19')).toBe('quinta')
    expect(weekdayName('2026-11-22')).toBe('domingo')
    expect(weekdayName('2026-11-16')).toBe('segunda')
    expect(weekdayName('2026-11-21')).toBe('sábado')
  })
})

describe('toChartMonths', () => {
  const months = toChartMonths(revenue)
  it('rotula o eixo e o mês', () => {
    expect(months.map(m => m.short)).toEqual(['Set', 'Out', 'Nov'])
    expect(months[1]!.label).toBe('outubro/2026')
  })
  it('o mês em andamento diz até quando vai', () => {
    expect(months[2]!.label).toBe('novembro/2026 (até 20/11)')
    expect(months[2]!.partial).toBe(true)
    expect(months[0]!.partial).toBe(false)
  })
  it('traz os valores em centavos', () => {
    expect(months[1]).toMatchObject({ key: '2026-10', netCents: 6_120_000, receivedCents: 6_270_000, refundedCents: 150_000 })
  })
})

describe('hasRevenue', () => {
  const mixed = (patch: Partial<ReturnType<typeof totals>>) => toChartMonths({
    ...revenue,
    months: [
      { month: '2026-10', ...totals(0, 0), partial: false },
      { month: '2026-11', ...totals(0, 0), ...patch, partial: true }
    ]
  })
  it('basta um mês com recebimento entre meses zerados', () => {
    expect(hasRevenue(mixed({ received_cents: 700, net_cents: 700 }))).toBe(true)
  })
  it('basta um mês só com estorno entre meses zerados', () => {
    expect(hasRevenue(mixed({ refunded_cents: 300, net_cents: -300 }))).toBe(true)
  })
  const empty = toChartMonths({ ...revenue, months: revenue.months.map(m => ({ ...m, ...totals(0, 0) })) })
  it('é falso sem recebimentos nem estornos', () => {
    expect(hasRevenue(empty)).toBe(false)
  })
  it('vê um recebimento', () => {
    expect(hasRevenue(toChartMonths(revenue))).toBe(true)
  })
  it('vê só um estorno', () => {
    const only = toChartMonths({ ...revenue, months: [{ month: '2026-11', ...totals(0, 500), partial: true }] })
    expect(hasRevenue(only)).toBe(true)
  })
})

describe('monthDelta', () => {
  const months = toChartMonths(revenue)
  it('mês fechado compara com o mês anterior', () => {
    const d = monthDelta(months, 1, revenue)
    expect(d.value).toBeCloseTo(((6_120_000 - 5_240_000) / 5_240_000) * 100)
    expect(d.base).toBe('setembro/2026')
  })
  it('mês em andamento compara com o mesmo período do mês anterior', () => {
    const d = monthDelta(months, 2, revenue)
    expect(d.value).toBeCloseTo(((4_380_000 - 3_940_000) / 3_940_000) * 100)
    expect(d.base).toBe('1 a 20 de outubro')
  })
  it('o primeiro mês não tem anterior', () => {
    expect(monthDelta(months, 0, revenue)).toEqual({ value: null, base: '' })
  })
  it('índice fora da lista não tem variação', () => {
    expect(monthDelta(months, 9, revenue)).toEqual({ value: null, base: '' })
  })
  it('base zero não tem variação', () => {
    const zero = { ...revenue, comparison: { ...revenue.comparison, net_cents: 0 } }
    expect(monthDelta(months, 2, zero).value).toBeNull()
  })
})

const occupancy: Occupancy = {
  through: '2026-11-19',
  weeks: [
    { start: '2026-11-09', capacity_minutes: 8820, booked_minutes: 7440, partial: false },
    { start: '2026-11-16', capacity_minutes: 6480, booked_minutes: 4740, partial: true }
  ],
  rooms: [
    { id: 'r1', name: 'Sala 1', capacity_minutes: 2940, booked_minutes: 2760 },
    { id: 'r2', name: 'Sala 2', capacity_minutes: 2940, booked_minutes: 0 }
  ]
}

describe('toChartWeeks', () => {
  const weeks = toChartWeeks(occupancy)
  it('rotula a semana pela segunda-feira', () => {
    expect(weeks[0]).toMatchObject({ key: '2026-11-09', short: '09/11', label: 'semana de 09/11', partial: false })
  })
  it('a semana em andamento diz até que dia vai', () => {
    expect(weeks[1]!.label).toBe('semana de 16/11 (até quinta)')
    expect(weeks[1]!.partial).toBe(true)
  })
  it('converte os minutos', () => {
    expect(weeks[1]).toMatchObject({ capacityMinutes: 6480, bookedMinutes: 4740 })
  })
})

describe('hasCapacity', () => {
  it('há quando alguma semana tem funcionamento', () => {
    expect(hasCapacity(toChartWeeks(occupancy))).toBe(true)
  })
  it('não há sem funcionamento', () => {
    const none = toChartWeeks({ ...occupancy, weeks: occupancy.weeks.map(w => ({ ...w, capacity_minutes: 0, booked_minutes: 0 })) })
    expect(hasCapacity(none)).toBe(false)
  })
  it('lista vazia não tem', () => {
    expect(hasCapacity([])).toBe(false)
  })
})

describe('tabelas alternativas', () => {
  it('receita: uma linha por mês, com variação ou traço', () => {
    const t = revenueTable(toChartMonths(revenue), revenue)
    expect(t.caption).toBe('Receita por mês, últimos 3 meses. Valores em reais, líquidos de estorno, por data de recebimento.')
    expect(t.columns).toEqual([
      { key: 'month', label: 'Mês' },
      { key: 'received', label: 'Recebido', numeric: true },
      { key: 'refunded', label: 'Estornos', numeric: true },
      { key: 'net', label: 'Receita líquida', numeric: true },
      { key: 'delta', label: 'Variação', numeric: true }
    ])
    expect(t.rows).toHaveLength(3)
    expect(t.rows[0]).toEqual({
      month: 'setembro/2026',
      received: nbsp('R$ 53.500,00'),
      refunded: nbsp('-R$ 1.100,00'),
      net: nbsp('R$ 52.400,00'),
      delta: '—'
    })
    expect(t.rows[1]!.delta).toBe('+16,8%')
    expect(t.rows[2]!.month).toBe('novembro/2026 (até 20/11)')
    expect(t.rows[2]!.delta).toBe('+11,2%')
  })
  it('receita sem estorno mostra R$ 0,00, não -R$ 0,00', () => {
    const t = revenueTable(toChartMonths({ ...revenue, months: [{ month: '2026-11', ...totals(1000, 0), partial: true }] }), revenue)
    expect(t.rows[0]!.refunded).toBe(nbsp('R$ 0,00'))
  })
  it('receita dos últimos meses: a variação do primeiro usa o mês que ficou de fora', () => {
    const t = revenueTable(toChartMonths(revenue), revenue, 2)
    expect(t.caption).toContain('últimos 2 meses')
    expect(t.rows.map(r => r.month)).toEqual(['outubro/2026', 'novembro/2026 (até 20/11)'])
    expect(t.rows[0]!.delta).toBe('+16,8%')
  })
  it('receita com mais meses pedidos do que existem mostra todos', () => {
    expect(revenueTable(toChartMonths(revenue), revenue, 12).rows).toHaveLength(3)
  })
  it('ocupação por semana: ocupadas, livres, capacidade e %', () => {
    const t = weeksTable(toChartWeeks(occupancy))
    expect(t.caption).toBe('Ocupação da agenda por semana: horas com consulta não cancelada sobre as horas de funcionamento de todas as salas.')
    expect(t.columns).toEqual([
      { key: 'week', label: 'Semana' },
      { key: 'booked', label: 'Horas ocupadas', numeric: true },
      { key: 'free', label: 'Horas livres', numeric: true },
      { key: 'capacity', label: 'Capacidade', numeric: true },
      { key: 'pct', label: 'Ocupação', numeric: true }
    ])
    expect(t.rows[0]).toEqual({ week: 'semana de 09/11', booked: '124 h', free: '23 h', capacity: '147 h', pct: '84%' })
    expect(t.rows[1]).toEqual({ week: 'semana de 16/11 (até quinta)', booked: '79 h', free: '29 h', capacity: '108 h', pct: '73%' })
  })
  it('ocupação por sala, inclusive sala sem consulta', () => {
    const t = roomsTable(occupancy.rooms, 8)
    expect(t.caption).toBe('Ocupação por sala nas últimas 8 semanas.')
    expect(t.columns).toEqual([
      { key: 'room', label: 'Sala' },
      { key: 'booked', label: 'Horas ocupadas', numeric: true },
      { key: 'capacity', label: 'Capacidade', numeric: true },
      { key: 'pct', label: 'Ocupação', numeric: true }
    ])
    expect(t.rows).toEqual([
      { room: 'Sala 1', booked: '46 h', capacity: '49 h', pct: '94%' },
      { room: 'Sala 2', booked: '0 min', capacity: '49 h', pct: '0%' }
    ])
  })
})

describe('occupancyHeadline', () => {
  const weeks = toChartWeeks(occupancy)
  it('resume a semana atual e a variação em pontos percentuais sobre a anterior', () => {
    const h = occupancyHeadline(weeks)!
    expect(h.current.key).toBe('2026-11-16')
    expect(h.pct).toBeCloseTo(73.148, 2)
    expect(h.deltaPp).toBeCloseTo(73.148 - 84.354, 2)
  })
  it('sem semana anterior não há variação', () => {
    expect(occupancyHeadline(weeks.slice(-1))!.deltaPp).toBeNull()
  })
  it('semana anterior sem funcionamento não serve de base', () => {
    const none = toChartWeeks({ ...occupancy, weeks: [{ ...occupancy.weeks[0]!, capacity_minutes: 0, booked_minutes: 0 }, occupancy.weeks[1]!] })
    expect(occupancyHeadline(none)!.deltaPp).toBeNull()
  })
  it('lista vazia não tem resumo', () => {
    expect(occupancyHeadline([])).toBeNull()
  })
})

describe('textos das sparklines para leitor de tela', () => {
  it('receita: primeiro, último e pico', () => {
    expect(revenueSparkLabel(toChartMonths(revenue))).toBe(
      `Receita líquida dos últimos 3 meses: de ${nbsp('R$ 52.400,00')} em setembro/2026 a ${nbsp('R$ 43.800,00')} em novembro/2026 (até 20/11), com pico de ${nbsp('R$ 61.200,00')} em outubro/2026.`
    )
  })
  it('receita: quando o último é o pico, diz que é o maior', () => {
    const rising = { ...revenue, months: [revenue.months[0]!, { ...revenue.months[2]!, received_cents: 9_000_000, net_cents: 9_000_000 - 90_000 }] }
    expect(revenueSparkLabel(toChartMonths(rising))).toContain('o maior do período')
  })
  it('receita sem meses não tem texto', () => {
    expect(revenueSparkLabel([])).toBe('')
  })
  it('ocupação: primeira, última e pico', () => {
    expect(occupancySparkLabel(toChartWeeks(occupancy))).toBe(
      'Ocupação das últimas 2 semanas: de 84% na semana de 09/11 a 73% na semana de 16/11 (até quinta), com pico de 84% na semana de 09/11.'
    )
  })
  it('ocupação: quando a última é o pico, diz que é a maior', () => {
    const rising = toChartWeeks({ ...occupancy, weeks: [occupancy.weeks[1]!, { ...occupancy.weeks[0]!, booked_minutes: 8820 }] })
    expect(occupancySparkLabel(rising)).toContain('a maior do período')
  })
  it('ocupação sem semanas não tem texto', () => {
    expect(occupancySparkLabel([])).toBe('')
  })
})

describe('chartState', () => {
  const base = { loading: false, failed: false, present: true, hasData: true }
  it.each([
    ['carregando vence tudo', { loading: true, failed: true, present: false, hasData: false }, 'loading'],
    ['falhou', { failed: true }, 'error'],
    ['não veio nada', { present: false }, 'error'],
    ['sem dados', { hasData: false }, 'empty'],
    ['com dados', {}, 'data'],
    ['falhou mesmo com dados antigos', { failed: true, hasData: true }, 'error']
  ])('%s', (_name, patch, want) => {
    expect(chartState({ ...base, ...patch })).toBe(want)
  })
})

describe('errorMessageOf', () => {
  it('usa a mensagem do erro', () => {
    expect(errorMessageOf(new Error('Sem permissão'))).toBe('Sem permissão')
    expect(errorMessageOf({ message: 'Fora do ar' })).toBe('Fora do ar')
  })
  it.each([[new Error('')], [{}], [null], [undefined], ['texto']])('sem mensagem (%s) usa o texto padrão', (e) => {
    expect(errorMessageOf(e)).toBe('Tente de novo em instantes.')
  })
})

describe('textos das sparklines: pico e último', () => {
  const month = (m: string, net: number, partial = false) => ({ month: m, ...totals(net, 0), partial })
  it('receita: empate no pico fica com o mês mais antigo', () => {
    const tied = { ...revenue, months: [month('2026-08', 100), month('2026-09', 500), month('2026-10', 500), month('2026-11', 50, true)] }
    expect(revenueSparkLabel(toChartMonths(tied))).toContain('pico de ' + nbsp('R$ 5,00') + ' em setembro/2026')
  })
  it('receita: com mais de dois meses o último é mesmo o último', () => {
    const three = { ...revenue, months: [month('2026-08', 100), month('2026-09', 200), month('2026-10', 300)] }
    const text = revenueSparkLabel(toChartMonths(three))
    expect(text).toContain('a ' + nbsp('R$ 3,00') + ' em outubro/2026')
    expect(text).toContain('o maior do período')
  })
  it('ocupação: empate no pico fica com a semana mais antiga', () => {
    const w = (start: string, booked: number) => ({ start, capacity_minutes: 1000, booked_minutes: booked, partial: false })
    const tied = toChartWeeks({ ...occupancy, weeks: [w('2026-11-02', 300), w('2026-11-09', 900), w('2026-11-16', 900), w('2026-11-23', 100)] })
    expect(occupancySparkLabel(tied)).toContain('pico de 90% na semana de 09/11')
  })
  it('ocupação: com mais de duas semanas a última é mesmo a última', () => {
    const w = (start: string, booked: number) => ({ start, capacity_minutes: 1000, booked_minutes: booked, partial: false })
    const rising = toChartWeeks({ ...occupancy, weeks: [w('2026-11-02', 100), w('2026-11-09', 200), w('2026-11-16', 700)] })
    const text = occupancySparkLabel(rising)
    expect(text).toContain('a 70% na semana de 16/11')
    expect(text).toContain('a maior do período')
  })
})

// --- heatmap por horário ----------------------------------------------------------

const cell = (weekday: number, hour: number, capacity: number, booked: number) =>
  ({ weekday, hour, capacity_minutes: capacity, booked_minutes: booked })

/** Seg e ter, 08h e 09h; ter 09h fechado; sábado só 08h. */
const heatmap: OccupancyHeatmap = {
  from: '2026-10-19',
  to: '2026-11-15',
  weeks: 4,
  cells: [
    cell(1, 8, 240, 120), // seg 08h: 50%
    cell(1, 9, 240, 240), // seg 09h: 100%
    cell(2, 8, 240, 60), // ter 08h: 25%
    cell(6, 8, 240, 24) // sáb 08h: 10%
  ]
}

describe('heatBin', () => {
  it.each([
    [0, 0], [24.9, 0], [25, 1], [49.9, 1], [50, 2], [74.9, 2], [75, 3], [89.9, 3], [90, 4], [100, 4]
  ])('%f%% cai na faixa %i', (pct, bin) => {
    expect(heatBin(pct)).toBe(bin)
  })
})

describe('toHeatGrid', () => {
  const grid = toHeatGrid(heatmap)!
  it('colunas: só os dias com funcionamento, de segunda a domingo', () => {
    expect(grid.days.map(d => d.short)).toEqual(['Seg', 'Ter', 'Sáb'])
    expect(grid.days.map(d => d.long)).toEqual(['segunda', 'terça', 'sábado'])
  })
  it('domingo vem por último quando abre', () => {
    const withSunday = toHeatGrid({ ...heatmap, cells: [...heatmap.cells, cell(0, 8, 240, 0)] })!
    expect(withSunday.days.map(d => d.short)).toEqual(['Seg', 'Ter', 'Sáb', 'Dom'])
  })
  it('linhas: da primeira à última hora com funcionamento', () => {
    expect(grid.rows.map(r => r.label)).toEqual(['08h', '09h'])
    const gap = toHeatGrid({ ...heatmap, cells: [cell(1, 8, 60, 0), cell(1, 13, 60, 0)] })!
    expect(gap.rows.map(r => r.label)).toEqual(['08h', '09h', '10h', '11h', '12h', '13h'])
    expect(gap.rows[2]!.cells).toEqual([null])
  })
  it('hora de um dígito leva zero à esquerda; hora de dois não', () => {
    expect(toHeatGrid({ ...heatmap, cells: [cell(1, 7, 60, 0), cell(1, 10, 60, 0)] })!.rows.map(r => r.label)).toEqual(['07h', '08h', '09h', '10h'])
  })
  it('célula: porcentagem e minutos; fechado é null', () => {
    expect(grid.rows[0]!.cells[0]).toMatchObject({ pct: 50, bookedMinutes: 120, capacityMinutes: 240, weekday: 1, hour: 8 })
    expect(grid.rows[1]!.cells[1]).toBeNull()
    expect(grid.rows[1]!.cells[2]).toBeNull()
  })
  it('média do dia pesa pelos minutos, não pela média das células', () => {
    // seg: (120 + 240) / (240 + 240) = 75%; ter: 25%; sáb: 10%
    expect(grid.days.map(d => d.avgPct)).toEqual([75, 25, 10])
    const weighted = toHeatGrid({ ...heatmap, cells: [cell(1, 8, 60, 60), cell(1, 9, 540, 0)] })!
    expect(weighted.days[0]!.avgPct).toBeCloseTo(10)
  })
  it('sem células não há quadro', () => {
    expect(toHeatGrid({ ...heatmap, cells: [] })).toBeNull()
  })
})

describe('hasHeatmap', () => {
  it('é verdadeiro com alguma célula', () => {
    expect(hasHeatmap(heatmap)).toBe(true)
  })
  it('é falso sem células', () => {
    expect(hasHeatmap({ ...heatmap, cells: [] })).toBe(false)
  })
})

describe('mais vazios, mais cheios e dia a dia', () => {
  const grid = toHeatGrid(heatmap)!
  it('mais vazios: do menor para o maior, empate pelo mais cedo na semana', () => {
    const slots = emptiestSlots(grid, 3)
    expect(slots.map(s => [s.weekday, s.hour, Math.round(s.pct)])).toEqual([[6, 8, 10], [2, 8, 25], [1, 8, 50]])
    const tied = toHeatGrid({ ...heatmap, cells: [cell(2, 8, 100, 50), cell(1, 9, 100, 50), cell(1, 8, 100, 50)] })!
    expect(emptiestSlots(tied, 3).map(s => [s.weekday, s.hour])).toEqual([[1, 8], [1, 9], [2, 8]])
  })
  it('mais cheios: do maior para o menor, empate pelo mais cedo na semana', () => {
    expect(busiestSlots(grid, 2).map(s => [s.weekday, s.hour, Math.round(s.pct)])).toEqual([[1, 9, 100], [1, 8, 50]])
    const tied = toHeatGrid({ ...heatmap, cells: [cell(2, 8, 100, 50), cell(1, 9, 100, 50), cell(1, 8, 100, 50)] })!
    expect(busiestSlots(tied, 3).map(s => [s.weekday, s.hour])).toEqual([[1, 8], [1, 9], [2, 8]])
  })
  it('pede mais do que existe: devolve todos', () => {
    expect(emptiestSlots(grid, 10)).toHaveLength(4)
    expect(busiestSlots(grid, 10)).toHaveLength(4)
  })
  it('não altera o quadro ao ordenar', () => {
    emptiestSlots(grid, 2)
    busiestSlots(grid, 2)
    expect(grid.rows[0]!.cells[0]).toMatchObject({ weekday: 1, hour: 8 })
  })
  it('dia mais e menos cheio', () => {
    expect(dayRanking(grid)).toEqual({ busiest: { name: 'segunda', pct: 75 }, emptiest: { name: 'sábado', pct: 10 } })
  })
  it('dia mais e menos cheio não depende da ordem dos dias na semana', () => {
    // seg 10%, ter 90%, qua 50%: o mais cheio é o do meio da lista, o menos cheio é o primeiro.
    const shuffled = toHeatGrid({ ...heatmap, cells: [cell(1, 8, 100, 10), cell(2, 8, 100, 90), cell(3, 8, 100, 50)] })!
    expect(dayRanking(shuffled)).toEqual({ busiest: { name: 'terça', pct: 90 }, emptiest: { name: 'segunda', pct: 10 } })
    // dois dias empatados: o resultado continua sendo um dos empatados.
    const reversed = toHeatGrid({ ...heatmap, cells: [cell(1, 8, 100, 90), cell(2, 8, 100, 50), cell(3, 8, 100, 10)] })!
    expect(dayRanking(reversed)).toEqual({ busiest: { name: 'segunda', pct: 90 }, emptiest: { name: 'quarta', pct: 10 } })
  })
  it('empate entre dias segue a ordem da semana: segunda primeiro, domingo por último', () => {
    const tied = toHeatGrid({ ...heatmap, cells: [cell(0, 8, 100, 50), cell(6, 8, 100, 50), cell(1, 8, 100, 50)] })!
    expect(emptiestSlots(tied, 3).map(s => s.weekday)).toEqual([1, 6, 0])
    expect(busiestSlots(tied, 3).map(s => s.weekday)).toEqual([1, 6, 0])
  })
  it('empate no mesmo dia segue a hora, da manhã para a noite', () => {
    const tied = toHeatGrid({ ...heatmap, cells: [cell(1, 15, 100, 50), cell(1, 9, 100, 50), cell(1, 11, 100, 50)] })!
    expect(emptiestSlots(tied, 3).map(s => s.hour)).toEqual([9, 11, 15])
    expect(busiestSlots(tied, 3).map(s => s.hour)).toEqual([9, 11, 15])
  })
  it('a porcentagem vence o dia e a hora', () => {
    const mixed = toHeatGrid({ ...heatmap, cells: [cell(1, 8, 100, 80), cell(6, 17, 100, 20), cell(3, 12, 100, 50)] })!
    expect(emptiestSlots(mixed, 3).map(s => s.pct)).toEqual([20, 50, 80])
    expect(busiestSlots(mixed, 3).map(s => s.pct)).toEqual([80, 50, 20])
  })
  it('com um dia só, é o mais e o menos cheio', () => {
    const one = toHeatGrid({ ...heatmap, cells: [cell(1, 8, 100, 50)] })!
    expect(dayRanking(one)).toEqual({ busiest: { name: 'segunda', pct: 50 }, emptiest: { name: 'segunda', pct: 50 } })
  })
  it('slotLabel', () => {
    expect(slotLabel('sexta', '17h')).toBe('Sexta, 17h')
  })
})

describe('heatmapTable', () => {
  const t = heatmapTable(toHeatGrid(heatmap)!, 4)
  it('legenda e colunas', () => {
    expect(t.caption).toBe('Ocupação por dia da semana e hora, média das últimas 4 semanas inteiras. "fechado" = fora do horário de funcionamento.')
    expect(t.columns).toEqual([
      { key: 'hour', label: 'Hora' },
      { key: 'd0', label: 'Seg', numeric: true },
      { key: 'd1', label: 'Ter', numeric: true },
      { key: 'd2', label: 'Sáb', numeric: true }
    ])
  })
  it('linhas com porcentagem ou "fechado"', () => {
    expect(t.rows).toEqual([
      { hour: '08h', d0: '50%', d1: '25%', d2: '10%' },
      { hour: '09h', d0: '100%', d1: 'fechado', d2: 'fechado' }
    ])
  })
})
