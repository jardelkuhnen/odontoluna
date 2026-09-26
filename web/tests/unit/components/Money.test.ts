import { describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import Money from '~/components/ui/Money.vue'

describe('Money', () => {
  it('formata centavos em reais', async () => {
    const w = await mountSuspended(Money, { props: { cents: 150000 } })
    expect(w.text()).toBe('R$ 1.500,00')
  })

  it('mostra o placeholder sem valor', async () => {
    const w = await mountSuspended(Money, { props: { cents: null, placeholder: 'n/d' } })
    expect(w.text()).toBe('n/d')
  })

  it('negativo fica em vermelho só com signed', async () => {
    const plain = await mountSuspended(Money, { props: { cents: -100 } })
    expect(plain.classes()).toContain('text-default')
    const signed = await mountSuspended(Money, { props: { cents: -100, signed: true } })
    expect(signed.classes()).toContain('text-[var(--color-danger-text)]')
  })
})
