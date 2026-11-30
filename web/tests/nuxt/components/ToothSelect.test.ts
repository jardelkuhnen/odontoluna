import { afterEach, describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import ToothSelect from '~/components/ui/ToothSelect.vue'

// O menu vai para o body (portal): desmonta ao fim de cada teste.
const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()!.unmount()
})

async function mount(modelValue = '') {
  const w = await mountSuspended(ToothSelect, {
    props: { 'modelValue': modelValue, 'onUpdate:modelValue': (v: string) => w.setProps({ modelValue: v }) },
    attachTo: document.body
  })
  mounted.push(w)
  return w
}

const options = () => [...document.body.querySelectorAll('[role="option"]')].map(o => o.textContent?.trim())
const groups = () => [...document.body.querySelectorAll('[data-slot="label"]')].map(o => o.textContent?.trim())

async function search(w: Awaited<ReturnType<typeof mount>>, text: string) {
  const input = w.find('input')
  await input.trigger('click')
  await input.setValue(text)
  await flushPromises()
}

describe('ToothSelect', () => {
  it('lista os 52 dentes FDI agrupados por quadrante, permanentes antes de decíduos', async () => {
    const w = await mount()
    await w.find('input').trigger('click')
    await flushPromises()

    expect(options()).toHaveLength(52)
    expect(options()[0]).toBe('11')
    expect(options()[31]).toBe('48')
    expect(options()[32]).toBe('51')
    expect(options().at(-1)).toBe('85')
    expect(groups()).toHaveLength(8)
    expect(groups()[0]).toBe('Permanentes · Superior direito (11–18)')
    expect(groups()[7]).toBe('Decíduos · Inferior direito (81–85)')
  })

  it('digitar o número filtra e escolher emite o código', async () => {
    const w = await mount()
    await search(w, '16')

    expect(options()).toEqual(['16'])
    expect(groups()).toEqual(['Permanentes · Superior direito (11–18)'])

    document.body.querySelector<HTMLElement>('[role="option"]')!.click()
    await flushPromises()
    expect(w.emitted('update:modelValue')).toEqual([['16']])
  })

  it.each(['19', '60', '99', '09'])('código inválido %s não oferece dente nem é emitido', async (code) => {
    const w = await mount()
    await search(w, code)

    expect(options()).toEqual([])
    expect(document.body.textContent).toContain('Dente inválido: use 11–48 ou 51–85')
    expect(w.emitted('update:modelValue')).toBeUndefined()
  })

  it('decíduo é encontrado pelo número', async () => {
    const w = await mount()
    await search(w, '85')
    expect(options()).toEqual(['85'])
    expect(groups()).toEqual(['Decíduos · Inferior direito (81–85)'])
  })

  it('mostra o dente já escolhido', async () => {
    const w = await mount('36')
    expect(w.find('input').element.value).toBe('36')
  })

  it('sem dente: campo vazio com a dica de busca', async () => {
    const w = await mount()
    expect(w.find('input').element.value).toBe('')
    expect(w.find('input').attributes('placeholder')).toBe('Ex.: 16')
  })

  it('limpar devolve texto vazio, nunca null', async () => {
    const w = await mount('36')
    await w.find('[aria-label="Limpar dente"]').trigger('click')
    await flushPromises()

    expect(w.emitted('update:modelValue')?.at(-1)).toEqual([''])
  })
})
