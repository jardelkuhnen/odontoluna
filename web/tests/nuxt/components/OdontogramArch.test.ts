import { describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import OdontogramArch from '~/components/odontogram/OdontogramArch.vue'
import type { OdontogramKind, OdontogramMark, OdontogramSurface } from '~/types/api'

function mark(tooth: number, kind: OdontogramKind, surface: OdontogramSurface | null = null, status: 'existing' | 'planned' = 'existing'): OdontogramMark {
  return { id: `${tooth}-${kind}-${surface}`, tooth, surface, kind, status, created_at: '', updated_at: '' }
}

const mount = (props: Record<string, unknown>) =>
  mountSuspended(OdontogramArch, { props: { dentition: 'permanent', marks: [], ...props } })

describe('OdontogramArch', () => {
  it('desenha 16 dentes por arcada permanente, cada um com as 5 faces', async () => {
    const w = await mount({})
    for (const id of ['arch-upper', 'arch-lower']) {
      expect(w.find(`[data-testid=${id}]`).findAll('[data-testid^="tooth-"]')).toHaveLength(16)
    }
    expect(w.findAll('[data-face]')).toHaveLength(32 * 5)
    expect(w.findAll('[data-testid^="face-36-"]').map(f => f.attributes('data-face')).sort())
      .toEqual(['buccal', 'distal', 'lingual', 'mesial', 'occlusal'])
  })

  it('numeração FDI correta nas pontas: 18 e 28 em cima, 48 e 38 embaixo', async () => {
    const w = await mount({})
    const labels = (id: string) => w.find(`[data-testid=${id}]`).findAll('text').map(t => t.text())
    expect(labels('arch-upper')).toEqual(['18', '17', '16', '15', '14', '13', '12', '11', '21', '22', '23', '24', '25', '26', '27', '28'])
    expect(labels('arch-lower')).toEqual(['48', '47', '46', '45', '44', '43', '42', '41', '31', '32', '33', '34', '35', '36', '37', '38'])
  })

  it('tocar numa face emite o dente e a face', async () => {
    const w = await mount({})
    await w.find('[data-testid="face-36-mesial"]').trigger('click')
    await w.find('[data-testid="face-11-buccal"]').trigger('keydown', { key: 'Enter' })
    expect(w.emitted('select')).toEqual([[36, 'mesial'], [11, 'buccal']])
  })

  it('só leitura: faces sem botão e sem emitir', async () => {
    const w = await mount({ readonly: true })
    expect(w.findAll('[role=button]')).toHaveLength(0)
    await w.find('[data-testid="face-36-mesial"]').trigger('click')
    expect(w.emitted('select')).toBeUndefined()
  })

  it('mantém as marcações: estado do dente, símbolo e face marcada', async () => {
    const w = await mount({ marks: [mark(36, 'crown'), mark(46, 'cavity', 'mesial', 'planned')] })
    expect(w.find('[data-testid=tooth-36]').attributes('data-state')).toBe('crown')
    expect(w.find('[data-testid=tooth-36] svg, [data-testid=tooth-36] circle').exists()).toBe(true)
    expect(w.find('[data-testid="face-46-mesial"]').attributes('fill')).toBe('url(#odo-cavity-planned)')
    expect(w.find('[data-testid="face-46-mesial"]').attributes('aria-label')).toBe('Dente 46, Mesial: Cárie (Planejado)')
  })

  it('dente selecionado e face selecionada ficam marcados', async () => {
    const w = await mount({ selectedTooth: 36, selectedSurface: 'mesial' })
    expect(w.find('[data-testid=tooth-36]').classes()).toContain('odo-selected')
    expect(w.find('[data-testid="face-36-mesial"]').attributes('aria-pressed')).toBe('true')
    expect(w.find('[data-testid="face-36-distal"]').attributes('aria-pressed')).toBe('false')
  })

  it('dentição mista: decíduos dentro dos permanentes', async () => {
    const w = await mount({ dentition: 'mixed' })
    expect(w.find('[data-testid=arch-upper]').findAll('[data-testid^="tooth-"]')).toHaveLength(26)
    expect(w.find('[data-testid=row-upper-deciduous]').exists()).toBe(true)
  })
})
