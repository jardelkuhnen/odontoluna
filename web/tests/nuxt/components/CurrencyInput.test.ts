import { describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import CurrencyInput from '~/components/ui/CurrencyInput.vue'

async function mountWith(modelValue: string, attrs: Record<string, unknown> = {}) {
  const updates: string[] = []
  // Faz o papel do pai com v-model: guarda o valor e devolve como prop.
  const w = await mountSuspended(CurrencyInput, {
    props: {
      'modelValue': modelValue,
      'onUpdate:modelValue': async (v: string) => {
        updates.push(v)
        await w.setProps({ modelValue: v })
      }
    },
    attrs
  })
  return { w, updates, input: w.find('input') }
}

describe('CurrencyInput', () => {
  it.each([
    ['150', '150,00'],
    ['150.5', '150,50'],
    ['150.00', '150,00'],
    ['1234.56', '1.234,56'],
    ['150.000', '150.000,00'],
    ['R$ 80,5', '80,50']
  ])('ao sair do campo, %j vira %j', async (typed, shown) => {
    const { input, updates } = await mountWith('')
    await input.setValue(typed)
    await input.trigger('blur')
    expect(updates.at(-1)).toBe(shown)
    expect(input.element.value).toBe(shown)
  })

  it.each(['', 'abc', '12,345', '150,00'])(
    'sem mudança ao sair do campo com %j (vazio, inválido ou já formatado)', async (value) => {
      const { input, updates } = await mountWith(value)
      await input.trigger('blur')
      expect(updates).toEqual([])
    }
  )

  it('mostra o prefixo R$ e usa números tabulares e teclado decimal', async () => {
    const { w, input } = await mountWith('10,00')
    expect(w.text()).toContain('R$')
    expect(input.element.value).toBe('10,00')
    expect(input.attributes('inputmode')).toBe('decimal')
    expect(input.attributes('autocomplete')).toBe('off')
    expect(input.classes()).toContain('tnum')
  })

  it('repassa atributos ao campo', async () => {
    const { input } = await mountWith('', { 'placeholder': '0,00', 'data-testid': 'valor' })
    expect(input.attributes('placeholder')).toBe('0,00')
    expect(input.attributes('data-testid')).toBe('valor')
  })
})
