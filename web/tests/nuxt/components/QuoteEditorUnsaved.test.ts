import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import QuotePage from '~/pages/quotes/[id]/index.vue'
import { ApiError } from '~/composables/useApi'
import type { Quote, User } from '~/types/api'

// JBK-158: o editor de orçamento não pode perder itens ao imprimir ou sair.
type Guard = () => boolean | Promise<boolean>
type Call = [string, { method?: string, body?: Record<string, unknown> }?]
const { fetchMock, navigateMock, toastAdd, guards } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(),
  navigateMock: vi.fn(),
  toastAdd: vi.fn(),
  guards: [] as Guard[]
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('navigateTo', () => navigateMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))
// O guard real só existe dentro do <NuxtPage>; aqui o teste o chama direto.
mockNuxtImport('onBeforeRouteLeave', () => (g: Guard) => {
  guards.push(g)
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
