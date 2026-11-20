import { describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import type { VueWrapper } from '@vue/test-utils'
import OccupancyHeatmap from '~/components/charts/OccupancyHeatmap.vue'
import type { OccupancyHeatmap as Heatmap } from '~/types/api'

const cell = (weekday: number, hour: number, capacity: number, booked: number) =>
  ({ weekday, hour, capacity_minutes: capacity, booked_minutes: booked })

/** Seg e ter, 08h e 09h (ter 09h fechado); sábado só 08h. */
const heatmap: Heatmap = {
  from: '2026-10-19',
  to: '2026-11-15',
  weeks: 4,
  cells: [cell(1, 8, 240, 120), cell(1, 9, 240, 240), cell(2, 8, 240, 60), cell(6, 8, 240, 24)]
}

const cells = (w: VueWrapper) => w.findAll('[data-testid="heatmap-cell"]')

describe('OccupancyHeatmap', () => {
  it('desenha uma célula por dia e hora, com o número e o horário fechado como traço', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap } })
    expect(cells(w)).toHaveLength(6) // 2 horas × 3 dias
    expect(cells(w).map(c => c.text())).toEqual(['50', '25', '10', '100', '—', '—'])
  })

  it('mostra o nome do dia com a média do dia e a hora', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap } })
    const text = w.get('[data-testid="heatmap-grid"]').text()
    expect(text).toContain('Seg')
    expect(text).toContain('75%')
    expect(text).toContain('08h')
    expect(text).toContain('09h')
  })

  it('cada célula é um botão com nome acessível', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap } })
    const labels = cells(w).map(c => c.attributes('aria-label'))
    expect(labels).toContain('segunda 08h: 50% ocupado')
    expect(labels).toContain('terça 09h: fechado')
    expect(cells(w).every(c => c.element.tagName === 'BUTTON')).toBe(true)
  })

  it('começa pedindo para escolher uma célula', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap } })
    expect(w.get('[data-testid="heatmap-detail"]').text()).toContain('Passe o mouse, toque ou use Tab')
  })

  it('o detalhe muda com o mouse, o foco e o clique', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap } })
    const detail = () => w.get('[data-testid="heatmap-detail"]').text()

    await cells(w)[0]!.trigger('mouseenter')
    expect(detail()).toContain('Segunda, 08h')
    expect(detail()).toContain('50% ocupado')
    expect(detail()).toContain('2 h de 4 h')
    expect(detail()).toContain('nas últimas 4 semanas')

    await cells(w)[1]!.trigger('focus')
    expect(detail()).toContain('Terça, 08h')
    expect(detail()).toContain('25% ocupado')

    await cells(w)[3]!.trigger('click')
    expect(detail()).toContain('Segunda, 09h')
    expect(detail()).toContain('100% ocupado')
  })

  it('horário fechado explica que não entra na conta', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap } })
    await cells(w)[4]!.trigger('click') // ter 09h
    expect(w.get('[data-testid="heatmap-detail"]').text()).toContain('Terça, 09h: fora do horário de funcionamento')
  })

  it('a célula escolhida fica marcada e as outras não', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap } })
    await cells(w)[2]!.trigger('click')
    const marked = cells(w).filter(c => c.classes().some(k => k.includes('outline-[var(--color-text)]')))
    expect(marked).toHaveLength(1)
    expect(marked[0]!.attributes('aria-label')).toBe('sábado 08h: 10% ocupado')
  })

  it('trocar os dados limpa a seleção', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap } })
    await cells(w)[0]!.trigger('click')
    await w.setProps({ heatmap: { ...heatmap, weeks: 8 } })
    expect(w.get('[data-testid="heatmap-detail"]').text()).toContain('Passe o mouse')
  })

  it('traz a leitura rápida com os mais vazios, os mais cheios e o dia', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap } })
    const quick = w.get('[data-testid="heatmap-quick"]').text()
    expect(quick).toContain('Mais vazios')
    expect(quick).toContain('Sábado, 08h')
    expect(quick).toContain('Mais cheios')
    expect(quick).toContain('Segunda, 09h')
    expect(quick).toContain('segunda (75%) e sábado (10%)')
  })

  it('o texto das células altas usa a tinta escura fixa; o das baixas, a cor do tema', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap } })
    expect(cells(w)[3]!.attributes('style')).toContain('#0F1116') // 100%
    expect(cells(w)[1]!.attributes('style')).toContain('var(--color-text)') // 25%
  })

  it('domingo aparece como coluna só quando a clínica abre', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap: { ...heatmap, cells: [...heatmap.cells, cell(0, 8, 240, 0)] } } })
    expect(w.get('[data-testid="heatmap-grid"]').text()).toContain('Dom')
    expect(cells(w)).toHaveLength(8) // 2 horas × 4 dias
  })

  it('sem horário de funcionamento não desenha nada', async () => {
    const w = await mountSuspended(OccupancyHeatmap, { props: { heatmap: { ...heatmap, cells: [] } } })
    expect(w.find('[data-testid="occupancy-heatmap"]').exists()).toBe(false)
  })
})
