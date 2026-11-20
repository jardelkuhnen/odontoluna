import { describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import OccupancyCard from '~/components/dashboard/OccupancyCard.vue'
import RevenueCard from '~/components/dashboard/RevenueCard.vue'
import RoomOccupancyCard from '~/components/dashboard/RoomOccupancyCard.vue'
import type { Occupancy, RevenueByMonth } from '~/types/api'

const nbsp = (s: string) => s.replace(/ /g, '\u00a0')
const totals = (received: number, refunded = 0) => ({ received_cents: received, refunded_cents: refunded, net_cents: received - refunded })

const revenue: RevenueByMonth = {
  through: '2026-11-20',
  months: [
    { month: '2026-09', ...totals(5_350_000, 110_000), partial: false },
    { month: '2026-10', ...totals(6_270_000, 150_000), partial: false },
    { month: '2026-11', ...totals(4_470_000, 90_000), partial: true }
  ],
  comparison: { month: '2026-10', through_day: 20, net_cents: 3_940_000 }
}

const occupancy: Occupancy = {
  through: '2026-11-19',
  weeks: [
    { start: '2026-11-09', capacity_minutes: 8820, booked_minutes: 7440, partial: false },
    { start: '2026-11-16', capacity_minutes: 6480, booked_minutes: 4740, partial: true }
  ],
  rooms: [
    { id: 'r1', name: 'Sala 1', capacity_minutes: 2940, booked_minutes: 2760 },
    { id: 'r2', name: 'Sala 2', capacity_minutes: 2940, booked_minutes: 1800 }
  ]
}

describe('RevenueCard', () => {
  it('mostra a receita do mês, a variação sobre o mesmo período e o link para Relatórios', async () => {
    const w = await mountSuspended(RevenueCard, { props: { state: 'data', revenue } })
    expect(w.text()).toContain('Receita de novembro (até hoje)')
    expect(w.get('[data-testid="revenue-value"]').text()).toBe(nbsp('R$ 43.800,00'))
    expect(w.get('[data-testid="chart-delta"]').text()).toBe('+11,2%')
    expect(w.text()).toContain('vs. 1 a 20 de outubro')
    expect(w.findAll('a').find(a => a.text().includes('Ver em Relatórios'))!.attributes('href')).toBe('/reports')
  })

  it('resume a série para o leitor de tela e traz a tabela alternativa escondida', async () => {
    const w = await mountSuspended(RevenueCard, { props: { state: 'data', revenue } })
    expect(w.get('[data-testid="sparkline"]').attributes('aria-label')).toContain('Receita líquida dos últimos 3 meses')
    const table = w.get('table')
    expect(table.element.parentElement!.className).toContain('sr-only')
    expect(table.findAll('tbody tr')).toHaveLength(3)
  })

  it('mês fechado não diz "até hoje"', async () => {
    const closed = { ...revenue, months: revenue.months.map(m => ({ ...m, partial: false })) }
    const w = await mountSuspended(RevenueCard, { props: { state: 'data', revenue: closed } })
    expect(w.text()).toContain('Receita de novembro')
    expect(w.text()).not.toContain('até hoje')
  })

  it.each([
    ['loading', '[data-testid="chart-loading"]'],
    ['empty', '[data-testid="chart-empty"]'],
    ['error', '[data-testid="chart-error"]']
  ] as const)('estado %s', async (state, selector) => {
    const w = await mountSuspended(RevenueCard, { props: { state, revenue: null } })
    expect(w.find(selector).exists()).toBe(true)
    expect(w.find('[data-testid="revenue-value"]').exists()).toBe(false)
  })

  it('o erro mostra a mensagem e pede para tentar de novo', async () => {
    const w = await mountSuspended(RevenueCard, { props: { state: 'error', revenue: null, errorMessage: 'Sem conexão' } })
    expect(w.get('[data-testid="chart-error"]').text()).toContain('Sem conexão')
    await w.get('[data-testid="chart-error"] button').trigger('click')
    expect(w.emitted('retry')).toHaveLength(1)
  })
})

describe('OccupancyCard', () => {
  it('mostra a ocupação da semana, os pontos percentuais e o total de horas', async () => {
    const w = await mountSuspended(OccupancyCard, { props: { state: 'data', occupancy } })
    expect(w.get('[data-testid="occupancy-value"]').text()).toBe('73%')
    expect(w.get('[data-testid="chart-delta"]').text()).toBe('−11,2 p.p.')
    expect(w.text()).toContain('vs. semana passada')
    expect(w.text()).toContain('79 h de 108 h ocupadas até quinta')
  })

  it('semana fechada não diz "até"', async () => {
    const closed = { ...occupancy, weeks: occupancy.weeks.map(x => ({ ...x, partial: false })) }
    const w = await mountSuspended(OccupancyCard, { props: { state: 'data', occupancy: closed } })
    expect(w.text()).not.toContain('até quinta')
  })

  it('traz o resumo para leitor de tela e a tabela escondida', async () => {
    const w = await mountSuspended(OccupancyCard, { props: { state: 'data', occupancy } })
    expect(w.get('[data-testid="sparkline"]').attributes('aria-label')).toContain('Ocupação das últimas 2 semanas')
    expect(w.get('table').findAll('tbody tr')).toHaveLength(2)
  })

  it('sem horário de funcionamento mostra o estado vazio com a orientação', async () => {
    const w = await mountSuspended(OccupancyCard, { props: { state: 'empty', occupancy: null } })
    expect(w.get('[data-testid="chart-empty"]').text()).toContain('Cadastre o horário de funcionamento')
  })
})

describe('RoomOccupancyCard', () => {
  it('lista as salas com a ocupação', async () => {
    const w = await mountSuspended(RoomOccupancyCard, { props: { state: 'data', occupancy } })
    const rows = w.get('[data-testid="room-meters"]').findAll('li')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.text()).toContain('Sala 1')
    expect(rows[0]!.text()).toContain('94%')
    expect(rows[1]!.text()).toContain('61%')
    expect(w.text()).toContain('Soma das últimas 2 semanas.')
  })

  it('erro oferece tentar de novo', async () => {
    const w = await mountSuspended(RoomOccupancyCard, { props: { state: 'error', occupancy: null } })
    await w.get('[data-testid="chart-error"] button').trigger('click')
    expect(w.emitted('retry')).toHaveLength(1)
  })
})
