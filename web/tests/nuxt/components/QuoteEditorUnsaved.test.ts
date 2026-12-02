import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import QuotePage from '~/pages/quotes/[id]/index.vue'
import { ApiError } from '~/composables/useApi'
import type { Quote, User } from '~/types/api'

// JBK-158: o editor de orçamento não pode perder itens ao imprimir ou sair.
type Guard = () => boolean | Promise<boolean>
type UpdateGuard = (to: { path: string }, from: { path: string }) => boolean | Promise<boolean>
type Call = [string, { method?: string, body?: Record<string, unknown> }?]
const { fetchMock, navigateMock, toastAdd, guards, updateGuards } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(),
  navigateMock: vi.fn(),
  toastAdd: vi.fn(),
  guards: [] as Guard[],
  updateGuards: [] as UpdateGuard[]
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('navigateTo', () => navigateMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))
// O guard real só existe dentro do <NuxtPage>; aqui o teste o chama direto.
mockNuxtImport('onBeforeRouteLeave', () => (g: Guard) => {
  guards.push(g)
})
mockNuxtImport('onBeforeRouteUpdate', () => (g: UpdateGuard) => {
  updateGuards.push(g)
})

const item = {
  id: 'i1', procedure_id: 'p1', plan_item_id: null, informational: false, description: 'Limpeza',
  tooth: null, quantity: 1, unit_price_cents: 15000, discount_cents: 0, total_cents: 15000, position: 0
}
const draft: Quote = {
  id: 'q1', number: 7, patient_id: 'pt1', patient_name: 'Maria', dentist_id: 'd1', dentist_name: 'Dra. Ana',
  plan_id: null, status: 'draft', subtotal_cents: 15000, discount_cents: 0, total_cents: 15000,
  valid_until: null, notes: null, presented_at: null, decided_at: null, rejection_reason: null,
  created_at: '2026-11-01T12:00:00Z', updated_at: '2026-11-01T12:00:00Z', items: [item]
}

let saveResult: () => Promise<unknown>
const putCall = () => fetchMock.mock.calls.find(([p, o]) => p === '/quotes/q1' && o?.method === 'PUT')

function mockApi(quote: Quote) {
  fetchMock.mockImplementation(async (path, opts) => {
    if (path === '/quotes/q1' && opts?.method === 'PUT') return await saveResult()
    if (path === '/quotes/q1') return { data: quote }
    if (path === '/professionals') return { data: [{ id: 'd1', name: 'Dra. Ana' }] }
    return { data: [] }
  })
}

// O modal vai para o body: desmonta ao fim de cada teste.
const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()!.unmount()
})

async function mount(quote: Quote = draft, role: User['role'] = 'dentist') {
  mockApi(quote)
  useState<Partial<User> | null>('auth:user').value = { id: 'u1', role }
  const w = await mountSuspended(QuotePage, { route: '/quotes/q1' })
  mounted.push(w)
  await flushPromises()
  return w
}
const byTestId = (id: string) => document.body.querySelector<HTMLElement>(`[data-testid="${id}"]`)
const leaveGuard = () => guards.at(-1)!
async function editDiscount(w: Awaited<ReturnType<typeof mount>>) {
  await w.find('[data-testid="quote-discount"]').setValue('10,00')
}
async function click(id: string) {
  byTestId(id)!.click()
  await flushPromises()
}

beforeEach(() => {
  fetchMock.mockReset()
  navigateMock.mockReset()
  toastAdd.mockReset()
  guards.length = 0
  updateGuards.length = 0
  saveResult = async () => ({ data: { ...draft, discount_cents: 1000, total_cents: 14000 } })
})

describe('Editor de orçamento — alterações não salvas', () => {
  it('sem alterações não mostra o aviso e o Salvar fica desabilitado', async () => {
    const w = await mount()
    expect(w.find('[data-testid="unsaved-changes"]').exists()).toBe(false)
    expect(w.find('[data-testid="save-quote"]').attributes('disabled')).toBeDefined()
  })

  it('editar dados ou remover item mostra "Alterações não salvas"', async () => {
    const w = await mount()
    await w.find('button[aria-label="Remover item"]').trigger('click')
    await flushPromises()
    await click('remove-item-confirm-button')
    expect(w.find('[data-testid="unsaved-changes"]').text()).toBe('Alterações não salvas')
    expect(w.find('[data-testid="save-quote"]').attributes('disabled')).toBeUndefined()
  })

  it('salvar limpa o aviso na hora', async () => {
    const w = await mount()
    await editDiscount(w)
    await w.find('[data-testid="save-quote"]').trigger('click')
    await flushPromises()
    expect(putCall()).toBeDefined()
    expect(w.find('[data-testid="unsaved-changes"]').exists()).toBe(false)
    expect(leaveGuard()()).toBe(true)
  })

  it('orçamento fora de rascunho não mostra aviso nem bloqueia a saída', async () => {
    const w = await mount({ ...draft, status: 'presented' })
    expect(w.find('[data-testid="unsaved-changes"]').exists()).toBe(false)
    expect(leaveGuard()()).toBe(true)
  })
})

describe('Editor de orçamento — Imprimir', () => {
  it('sem alterações abre a impressão sem salvar', async () => {
    const w = await mount()
    await w.find('[data-testid="print-quote"]').trigger('click')
    await flushPromises()
    expect(putCall()).toBeUndefined()
    expect(navigateMock).toHaveBeenCalledWith('/quotes/q1/print')
  })

  it('com alterações salva antes de abrir a impressão', async () => {
    const w = await mount()
    await editDiscount(w)
    await w.find('[data-testid="print-quote"]').trigger('click')
    await flushPromises()
    const [, opts] = putCall()!
    expect(opts!.body).toMatchObject({ discount_cents: 1000 })
    expect(navigateMock).toHaveBeenCalledWith('/quotes/q1/print')
    // A navegação depois de salvar não pede confirmação.
    expect(leaveGuard()()).toBe(true)
  })

  it('se salvar falhar, mostra o erro e não navega', async () => {
    saveResult = async () => {
      throw new ApiError(409, 'conflict', 'Orçamento não está em rascunho', {})
    }
    const w = await mount()
    await editDiscount(w)
    await w.find('[data-testid="print-quote"]').trigger('click')
    await flushPromises()
    expect(navigateMock).not.toHaveBeenCalled()
    expect(w.text()).toContain('Orçamento não está em rascunho')
    expect(w.find('[data-testid="unsaved-changes"]').exists()).toBe(true)
  })

  it('com dados inválidos não chama a API nem navega', async () => {
    const w = await mount()
    await w.find('[data-testid="quote-discount"]').setValue('999,00')
    await w.find('[data-testid="print-quote"]').trigger('click')
    await flushPromises()
    expect(putCall()).toBeUndefined()
    expect(navigateMock).not.toHaveBeenCalled()
  })
})

describe('Editor de orçamento — sair com alterações pendentes', () => {
  it('sem alterações a saída segue sem modal', async () => {
    await mount()
    expect(leaveGuard()()).toBe(true)
    expect(byTestId('leave-confirm')).toBeNull()
  })

  it('Continuar editando cancela a saída e fecha o modal', async () => {
    const w = await mount()
    await editDiscount(w)
    const leaving = leaveGuard()()
    await flushPromises()
    expect(byTestId('leave-confirm')!.textContent).toContain('Há alterações não salvas no orçamento.')

    await click('leave-stay')
    await expect(leaving).resolves.toBe(false)
    expect(byTestId('leave-confirm')).toBeNull()
    expect(putCall()).toBeUndefined()
  })

  it('Sair sem salvar libera a saída sem chamar a API', async () => {
    const w = await mount()
    await editDiscount(w)
    const leaving = leaveGuard()()
    await flushPromises()
    await click('leave-discard')
    await expect(leaving).resolves.toBe(true)
    expect(putCall()).toBeUndefined()
  })

  it('Salvar e sair grava e libera a saída', async () => {
    const w = await mount()
    await editDiscount(w)
    const leaving = leaveGuard()()
    await flushPromises()
    await click('leave-save')
    await expect(leaving).resolves.toBe(true)
    expect(putCall()).toBeDefined()
  })

  it('Salvar e sair com erro fica na página e mostra o erro', async () => {
    saveResult = async () => {
      throw new ApiError(409, 'conflict', 'Orçamento não está em rascunho', {})
    }
    const w = await mount()
    await editDiscount(w)
    const leaving = leaveGuard()()
    await flushPromises()
    await click('leave-save')
    await expect(leaving).resolves.toBe(false)
    expect(w.text()).toContain('Orçamento não está em rascunho')
  })

  it('fechar a aba com alterações pede confirmação do navegador', async () => {
    const w = await mount()
    const clean = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(clean)
    expect(clean.defaultPrevented).toBe(false)

    await editDiscount(w)
    const dirty = new Event('beforeunload', { cancelable: true })
    // Navegadores antigos leem o returnValue (string) do BeforeUnloadEvent.
    Object.defineProperty(dirty, 'returnValue', { value: 'x', writable: true })
    window.dispatchEvent(dirty)
    expect(dirty.defaultPrevented).toBe(true)
    expect((dirty as unknown as { returnValue: unknown }).returnValue).toBe('')
  })

  it('desmontar com o modal aberto cancela a saída pendente', async () => {
    const w = await mount()
    await editDiscount(w)
    const leaving = leaveGuard()()
    await flushPromises()
    mounted.pop()!.unmount()
    await expect(leaving).resolves.toBe(false)
    void w
  })

  it('desmontar remove o aviso de fechar a aba', async () => {
    const w = await mount()
    await editDiscount(w)
    mounted.pop()!.unmount()
    const e = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(e)
    expect(e.defaultPrevented).toBe(false)
    void w
  })
})

// JBK-169: /quotes/a → /quotes/b fica na mesma rota; o guard de update pede a confirmação.
describe('Editor de orçamento — ir direto para outro orçamento', () => {
  const updateGuard = () => updateGuards.at(-1)!
  const toOther = () => updateGuard()({ path: '/quotes/q2' }, { path: '/quotes/q1' })

  it('sem alterações, a troca segue sem modal', async () => {
    await mount()
    expect(toOther()).toBe(true)
    expect(byTestId('leave-confirm')).toBeNull()
  })

  it('com alterações, pede confirmação; Continuar editando fica', async () => {
    const w = await mount()
    await editDiscount(w)
    const leaving = toOther()
    await flushPromises()
    expect(byTestId('leave-confirm')!.textContent).toContain('Há alterações não salvas no orçamento.')
    await click('leave-stay')
    await expect(leaving).resolves.toBe(false)
  })

  it('com alterações, Salvar e sair grava e libera a troca', async () => {
    const w = await mount()
    await editDiscount(w)
    const leaving = toOther()
    await flushPromises()
    await click('leave-save')
    await expect(leaving).resolves.toBe(true)
    expect(putCall()).toBeDefined()
  })

  it('mudança só de query ou hash no mesmo orçamento não pede confirmação', async () => {
    const w = await mount()
    await editDiscount(w)
    expect(updateGuard()({ path: '/quotes/q1' }, { path: '/quotes/q1' })).toBe(true)
    expect(byTestId('leave-confirm')).toBeNull()
  })
})

// JBK-169: "Imprimir" é link real; o clique do meio abre a versão salva em outra aba.
describe('Editor de orçamento — Imprimir como link', () => {
  // A página não fica no body (só o modal): o link é buscado no wrapper.
  let print: HTMLElement
  async function mountPrint(quote: Quote = draft) {
    const w = await mount(quote)
    print = w.find('[data-testid="print-quote"]').element as HTMLElement
    return w
  }
  async function clickPrint(type: 'click' | 'auxclick', init: MouseEventInit = {}) {
    const ev = new MouseEvent(type, { bubbles: true, cancelable: true, button: 0, ...init })
    print.dispatchEvent(ev)
    await flushPromises()
    return ev
  }
  const warned = () => toastAdd.mock.calls.some(([t]) => (t as { title: string }).title === 'A impressão mostra a versão salva')

  it('tem href para a impressão', async () => {
    await mountPrint()
    expect(print.getAttribute('href')).toBe('/quotes/q1/print')
  })

  it('clique normal é interceptado e passa pelo salvar', async () => {
    const w = await mountPrint()
    await editDiscount(w)
    // Sem o preventDefault, o RouterLink navegaria antes de salvar.
    const push = vi.spyOn(useRouter(), 'push')
    const ev = await clickPrint('click')
    expect(push).not.toHaveBeenCalled()
    push.mockRestore()
    expect(ev.defaultPrevented).toBe(true)
    expect(putCall()).toBeDefined()
    expect(navigateMock).toHaveBeenCalledWith('/quotes/q1/print')
    expect(warned()).toBe(false)
  })

  it.each([
    ['Ctrl+clique', { ctrlKey: true }],
    ['Cmd+clique', { metaKey: true }],
    ['Shift+clique', { shiftKey: true }],
    ['Alt+clique', { altKey: true }],
    ['clique com outro botão', { button: 1 }]
  ])('%s deixa o navegador abrir a outra aba, sem salvar', async (_, init) => {
    const w = await mountPrint()
    await editDiscount(w)
    const ev = await clickPrint('click', init)
    expect(ev.defaultPrevented).toBe(false)
    expect(putCall()).toBeUndefined()
    expect(navigateMock).not.toHaveBeenCalled()
    expect(warned()).toBe(true)
  })

  it('clique do meio (auxclick) com alterações avisa que a aba mostra a versão salva', async () => {
    const w = await mountPrint()
    await editDiscount(w)
    const ev = await clickPrint('auxclick', { button: 1 })
    expect(ev.defaultPrevented).toBe(false)
    expect(putCall()).toBeUndefined()
    expect(warned()).toBe(true)
  })

  it('auxclick de outro botão (direito) não avisa', async () => {
    const w = await mountPrint()
    await editDiscount(w)
    await clickPrint('auxclick', { button: 2 })
    expect(warned()).toBe(false)
  })

  it('clique do meio sem alterações não avisa', async () => {
    await mountPrint()
    await clickPrint('auxclick', { button: 1 })
    await clickPrint('click', { ctrlKey: true })
    expect(warned()).toBe(false)
  })
})

// JBK-168: remover item pede confirmação; cancelar mantém o item como estava.
describe('Editor de orçamento — remover item', () => {
  const second = { ...item, id: 'i2', description: 'Restauração', unit_price_cents: 20000, total_cents: 20000, position: 1 }
  const twoItems: Quote = { ...draft, subtotal_cents: 35000, total_cents: 35000, items: [item, second] }
  const rows = (w: Awaited<ReturnType<typeof mount>>) => w.findAll('[data-testid="quote-items"] li')
  async function askRemove(w: Awaited<ReturnType<typeof mount>>, index: number) {
    await w.findAll('button[aria-label="Remover item"]')[index]!.trigger('click')
    await flushPromises()
  }

  it('o botão só abre a confirmação, citando o item, sem remover nem marcar alterações', async () => {
    const w = await mount(twoItems)
    await askRemove(w, 1)
    expect(byTestId('remove-item-confirm')!.textContent).toContain('“Restauração”')
    expect(rows(w)).toHaveLength(2)
    expect(w.find('[data-testid="unsaved-changes"]').exists()).toBe(false)
  })

  it('Cancelar fecha o modal e mantém itens, ordem e totais', async () => {
    const w = await mount(twoItems)
    const before = w.find('[data-testid="quote-items"]').text()
    const total = w.text()
    await askRemove(w, 0)
    await click('remove-item-cancel')
    expect(byTestId('remove-item-confirm')).toBeNull()
    expect(w.find('[data-testid="quote-items"]').text()).toBe(before)
    expect(w.text()).toBe(total)
    expect(w.find('[data-testid="unsaved-changes"]').exists()).toBe(false)
  })

  it('Remover item tira só o item escolhido, atualiza o total e marca alterações', async () => {
    const w = await mount(twoItems)
    await askRemove(w, 0)
    await click('remove-item-confirm-button')
    expect(byTestId('remove-item-confirm')).toBeNull()
    expect(rows(w)).toHaveLength(1)
    expect(rows(w)[0]!.text()).toContain('Restauração')
    expect(w.find('[data-testid="unsaved-changes"]').exists()).toBe(true)
    expect(w.text()).toContain('R$')
    expect(putCall()).toBeUndefined()
  })

  it('depois de cancelar, remover outro item não apaga o anterior', async () => {
    const w = await mount(twoItems)
    await askRemove(w, 0)
    await click('remove-item-cancel')
    await askRemove(w, 1)
    await click('remove-item-confirm-button')
    expect(rows(w)).toHaveLength(1)
    expect(rows(w)[0]!.text()).toContain('Limpeza')
  })
})
