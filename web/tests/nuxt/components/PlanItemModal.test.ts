import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import PlanItemModal from '~/components/plans/PlanItemModal.vue'
import type { PlanItemForm } from '~/composables/useTreatmentPlans'
import type { Procedure } from '~/types/api'

// JBK-188: o dente do item é escolhido num seletor FDI; código inválido não salva.

const { proceduresApi } = vi.hoisted(() => ({ proceduresApi: { list: vi.fn() } }))
mockNuxtImport('useProcedures', () => () => proceduresApi)

const procedure = { id: 'p1', name: 'Restauração', price_cents: 15000 } as Procedure
const item: PlanItemForm = {
  procedure_id: 'p1', name: 'Restauração', item_type: 'fixed', description: '', tooth: '', dentist_id: '',
  sessions: 1, unit_price_cents: 15000, discount: '', interval_days: 30
}

// O modal vai para o body: desmonta ao fim de cada teste.
const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()!.unmount()
})
beforeEach(() => {
  proceduresApi.list.mockReset()
  proceduresApi.list.mockResolvedValue({ data: [procedure], meta: { page: 1, page_size: 20, total: 1 } })
})

async function mount(props: { item?: PlanItemForm | null } = {}) {
  const w = await mountSuspended(PlanItemModal, { props: { open: true, professionals: [], ...props } })
  mounted.push(w)
  await flushPromises()
  return w
}

const toothInput = () => document.body.querySelector<HTMLInputElement>('input[data-testid="item-tooth"]')!
const options = () => [...document.body.querySelectorAll('[role="option"]')].map(o => o.textContent?.trim())
const saveButton = () => document.body.querySelector<HTMLButtonElement>('button[form="plan-item-form"]')!

async function typeTooth(code: string) {
  toothInput().click()
  toothInput().value = code
  toothInput().dispatchEvent(new Event('input', { bubbles: true }))
  await flushPromises()
}
async function pickTooth(code: string) {
  await typeTooth(code)
  document.body.querySelector<HTMLElement>('[role="option"]')!.click()
  await flushPromises()
}
async function save() {
  saveButton().click()
  await flushPromises()
}

describe('PlanItemModal — dente FDI', () => {
  it('item existente com dente abre com o dente selecionado', async () => {
    await mount({ item: { ...item, tooth: '36' } })
    expect(toothInput().value).toBe('36')
  })

  it('item sem dente abre com o campo vazio e salva (dente é opcional)', async () => {
    const w = await mount({ item })
    expect(toothInput().value).toBe('')

    await save()
    expect(w.emitted('save')).toEqual([[{ ...item, tooth: '' }]])
  })

  it('digitar o número oferece só aquele dente e o escolhido vai no item salvo', async () => {
    const w = await mount({ item })
    await typeTooth('23')
    expect(options()).toEqual(['23'])

    document.body.querySelector<HTMLElement>('[role="option"]')!.click()
    await flushPromises()
    await save()
    expect(w.emitted('save')).toEqual([[{ ...item, tooth: '23' }]])
  })

  it('escolher outro dente troca o dente do item existente', async () => {
    const w = await mount({ item: { ...item, tooth: '36' } })
    await pickTooth('85')
    await save()
    expect(w.emitted('save')?.[0]?.[0]).toMatchObject({ tooth: '85' })
  })

  it.each(['19', '60', '99'])('código %s não é oferecido no seletor', async (code) => {
    await mount({ item })
    await typeTooth(code)
    expect(options()).toEqual([])
  })

  it.each(['19', '60', '99'])('item carregado com o código inválido %s não salva e mostra o erro', async (code) => {
    const w = await mount({ item: { ...item, tooth: code } })
    await save()
    expect(w.emitted('save')).toBeUndefined()
    expect(document.body.textContent).toContain('Dente inválido (notação FDI, ex.: 16)')
  })

  it('limpar o dente salva sem dente', async () => {
    const w = await mount({ item: { ...item, tooth: '36' } })
    document.body.querySelector<HTMLElement>('[aria-label="Limpar dente"]')!.click()
    await flushPromises()
    await save()
    expect(w.emitted('save')?.[0]?.[0]).toMatchObject({ tooth: '' })
  })

  it('item novo: escolhe o procedimento, depois o dente', async () => {
    const w = await mount()
    document.body.querySelector<HTMLElement>('[data-testid="procedure-option"]')!.click()
    await flushPromises()
    await pickTooth('11')
    await save()
    expect(w.emitted('save')?.[0]?.[0]).toMatchObject({ procedure_id: 'p1', tooth: '11' })
  })
})
