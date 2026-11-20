import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'
import { CHART_HEATMAP_WEEKS, CHART_MONTHS, CHART_WEEKS, useChartData } from '~/composables/useChartData'
import type { Occupancy, OccupancyHeatmap, RevenueByMonth } from '~/types/api'

const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(url: string) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

const totals = (received: number, refunded = 0) => ({ received_cents: received, refunded_cents: refunded, net_cents: received - refunded })

function revenue(patch: Partial<RevenueByMonth> = {}): RevenueByMonth {
  return {
    through: '2026-11-20',
    months: [
      { month: '2026-10', ...totals(6_270_000), partial: false },
      { month: '2026-11', ...totals(4_470_000), partial: true }
    ],
    comparison: { month: '2026-10', through_day: 20, net_cents: 3_940_000 },
    ...patch
  }
}

function occupancy(capacity = 8820): Occupancy {
  return {
    through: '2026-11-19',
    weeks: [{ start: '2026-11-16', capacity_minutes: capacity, booked_minutes: capacity / 2, partial: true }],
    rooms: [{ id: 'r1', name: 'Sala 1', capacity_minutes: capacity, booked_minutes: capacity / 2 }]
  }
}

/** Falha da API no formato que o `$fetch` entrega (envelope de erro, AGENTS.md §8). */
class Failure {
  constructor(public status: number, public message: string) {}
}

function heatmap(cells = 1): OccupancyHeatmap {
  return {
    from: '2026-10-19',
    to: '2026-11-15',
    weeks: 4,
    cells: Array.from({ length: cells }, (_, i) => ({ weekday: 1, hour: 8 + i, capacity_minutes: 240, booked_minutes: 120 }))
  }
}

function answer(routes: { revenue?: unknown, occupancy?: unknown, heatmap?: unknown }) {
  const reply = (value: unknown) => {
    if (value instanceof Failure) throw { status: value.status, data: { error: { code: 'failed', message: value.message } } }
    return { data: value }
  }
  fetchMock.mockImplementation(async (url: string) => {
    if (url.startsWith('/reports/revenue-by-month')) return reply(routes.revenue)
    if (url.startsWith('/occupancy/heatmap')) return reply(routes.heatmap)
    if (url.startsWith('/occupancy')) return reply(routes.occupancy)
    throw new Error(`rota inesperada ${url}`)
  })
}

async function use(options: Parameters<typeof useChartData>[0]) {
  let data!: ReturnType<typeof useChartData>
  await mountSuspended(defineComponent({
    setup() {
      data = useChartData(options)
      return () => null
    }
  }))
  return data
}

beforeEach(() => {
  fetchMock.mockReset()
})

describe('useChartData', () => {
  it('começa carregando', async () => {
    answer({ revenue: revenue(), occupancy: occupancy() })
    const d = await use({ revenue: true })
    expect(d.revenueState.value).toBe('loading')
    expect(d.occupancyState.value).toBe('loading')
  })

  it('admin: lê receita e ocupação e fica com dados', async () => {
    answer({ revenue: revenue(), occupancy: occupancy() })
    const d = await use({ revenue: true })
    await d.load()

    const urls = fetchMock.mock.calls.map(c => c[0])
    expect(urls).toEqual(expect.arrayContaining([`/reports/revenue-by-month?months=${CHART_MONTHS}`, `/occupancy?weeks=${CHART_WEEKS}`]))
    expect(d.revenueState.value).toBe('data')
    expect(d.occupancyState.value).toBe('data')
    expect(d.months.value.map(m => m.short)).toEqual(['Out', 'Nov'])
    expect(d.weeks.value).toHaveLength(1)
  })

  it('sem receita (outros papéis): só lê a ocupação', async () => {
    answer({ occupancy: occupancy() })
    const d = await use({ revenue: false })
    await d.load()

    expect(fetchMock.mock.calls.map(c => c[0])).toEqual([`/occupancy?weeks=${CHART_WEEKS}`])
    expect(d.occupancyState.value).toBe('data')
    expect(d.revenue.value).toBeNull()
  })

  it('cada gráfico falha sozinho e guarda a mensagem', async () => {
    answer({ revenue: new Failure(403, 'Sem permissão'), occupancy: occupancy() })
    const d = await use({ revenue: true })
    await d.load()

    expect(d.revenueState.value).toBe('error')
    expect(d.revenueError.value).toBe('Sem permissão')
    expect(d.occupancyState.value).toBe('data')
    expect(d.occupancyError.value).toBeNull()
  })

  it('erro sem mensagem usa o texto padrão', async () => {
    answer({ revenue: revenue(), occupancy: new Failure(500, '') })
    const d = await use({ revenue: true })
    await d.load()

    expect(d.occupancyState.value).toBe('error')
    expect(d.occupancyError.value).toBe('Tente de novo em instantes.')
  })

  it('tentar de novo limpa o erro e recarrega', async () => {
    answer({ revenue: new Failure(500, 'falhou'), occupancy: occupancy() })
    const d = await use({ revenue: true })
    await d.load()
    expect(d.revenueState.value).toBe('error')

    answer({ revenue: revenue(), occupancy: occupancy() })
    await d.load()
    expect(d.revenueError.value).toBeNull()
    expect(d.revenueState.value).toBe('data')
  })

  it('sem movimento nem horário: estado vazio', async () => {
    const zero = revenue({ months: [{ month: '2026-11', ...totals(0), partial: true }] })
    answer({ revenue: zero, occupancy: occupancy(0) })
    const d = await use({ revenue: true })
    await d.load()

    expect(d.revenueState.value).toBe('empty')
    expect(d.occupancyState.value).toBe('empty')
  })

  it('a receita só é vazia se os meses mostrados não tiverem movimento', async () => {
    const old = revenue({
      months: [
        { month: '2026-01', ...totals(500_000), partial: false },
        ...Array.from({ length: 6 }, (_, i) => ({ month: `2026-0${i + 5}`, ...totals(0), partial: false }))
      ]
    })
    answer({ revenue: old, occupancy: occupancy() })
    const count = ref(12)
    const d = await use({ revenue: true, months: count })
    await d.load()
    expect(d.revenueState.value).toBe('data')

    count.value = 6
    await flushPromises()
    expect(d.revenueState.value).toBe('empty')
  })

  it('com heatmap: lê a média por horário e fica com dados', async () => {
    answer({ revenue: revenue(), occupancy: occupancy(), heatmap: heatmap() })
    const d = await use({ revenue: true, heatmap: true })
    await d.load()

    expect(fetchMock.mock.calls.map(c => c[0])).toContain(`/occupancy/heatmap?weeks=${CHART_HEATMAP_WEEKS}`)
    expect(d.heatmapState.value).toBe('data')
    expect(d.heatmap.value!.cells).toHaveLength(1)
  })

  it('sem pedir heatmap, não lê a rota', async () => {
    answer({ revenue: revenue(), occupancy: occupancy() })
    const d = await use({ revenue: true })
    await d.load()

    expect(fetchMock.mock.calls.map(c => c[0]).some(u => u.startsWith('/occupancy/heatmap'))).toBe(false)
    expect(d.heatmap.value).toBeNull()
  })

  it('o heatmap falha sozinho e guarda a mensagem', async () => {
    answer({ revenue: revenue(), occupancy: occupancy(), heatmap: new Failure(500, 'Fora do ar') })
    const d = await use({ revenue: true, heatmap: true })
    await d.load()

    expect(d.heatmapState.value).toBe('error')
    expect(d.heatmapError.value).toBe('Fora do ar')
    expect(d.occupancyState.value).toBe('data')
    expect(d.revenueState.value).toBe('data')
  })

  it('heatmap sem horário de funcionamento: estado vazio', async () => {
    answer({ revenue: revenue(), occupancy: occupancy(), heatmap: heatmap(0) })
    const d = await use({ revenue: true, heatmap: true })
    await d.load()

    expect(d.heatmapState.value).toBe('empty')
  })

  it('erro de outro gráfico não derruba o heatmap, e tentar de novo limpa o erro do heatmap', async () => {
    answer({ revenue: revenue(), occupancy: new Failure(500, 'x'), heatmap: new Failure(500, 'y') })
    const d = await use({ revenue: true, heatmap: true })
    await d.load()
    expect(d.heatmapError.value).toBe('y')

    answer({ revenue: revenue(), occupancy: occupancy(), heatmap: heatmap() })
    await d.load()
    expect(d.heatmapError.value).toBeNull()
    expect(d.heatmapState.value).toBe('data')
  })
})
