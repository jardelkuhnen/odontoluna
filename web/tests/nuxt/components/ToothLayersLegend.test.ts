import { describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import ToothLayersLegend from '~/components/odontogram/ToothLayersLegend.vue'
import { LAYERS } from '~/utils/odontogram3d/anatomy'

describe('ToothLayersLegend', () => {
  it('lista as sete camadas com nome, texto e a cor do token', async () => {
    const w = await mountSuspended(ToothLayersLegend, { props: { modelValue: null } })
    const buttons = w.findAll('button')
    expect(buttons).toHaveLength(7)
    LAYERS.forEach((layer, i) => {
      const b = buttons[i]!
      expect(b.text()).toContain(layer.label)
      expect(b.text()).toContain(layer.text)
      expect(b.attributes('data-testid')).toBe(`layer-${layer.key}`)
      expect(b.attributes('aria-pressed')).toBe('false')
      expect(b.find('span').attributes('style')).toContain(`--color-anat-${layer.key}`)
    })
    expect(w.find('[role=group]').attributes('aria-label')).toBe('Camadas do dente')
  })

  it('marca só a camada em destaque', async () => {
    const w = await mountSuspended(ToothLayersLegend, { props: { modelValue: 'pulp' } })
    const pressed = w.findAll('button').filter(b => b.attributes('aria-pressed') === 'true')
    expect(pressed.map(b => b.attributes('data-testid'))).toEqual(['layer-pulp'])
  })

  it('tocar numa camada a destaca; tocar na destacada volta ao corte', async () => {
    const w = await mountSuspended(ToothLayersLegend, { props: { modelValue: 'pulp' } })
    await w.find('[data-testid=layer-dentin]').trigger('click')
    await w.find('[data-testid=layer-pulp]').trigger('click')
    expect(w.emitted('update:modelValue')).toEqual([['dentin'], [null]])
  })
})
