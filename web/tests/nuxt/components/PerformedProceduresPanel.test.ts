import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import PerformedProceduresPanel from '~/components/agenda/PerformedProceduresPanel.vue'
import { ApiError } from '~/composables/useApi'
import type { Appointment } from '~/types/api'

type Call = [string, { query?: Record<string, unknown> }?]
const { fetchMock, toastAdd } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(),
  toastAdd: vi.fn()
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))

const appointment = { id: 'a1', status: 'in_treatment' } as Appointment
const catalog = [
  { id: 'p1', name: 'Limpeza' },
  { id: 'p2', name: 'Restauração' }
]
const catalogCalls = () => fetchMock.mock.calls.filter(([path]) => path === '/procedures')
const debounce = () => new Promise(resolve => setTimeout(resolve, 350))

function mockApi(procedures: () => Promise<unknown>) {
  fetchMock.mockImplementation(async (path) => {
    if (path === '/appointments/a1/procedures') return { data: [] }
    if (path === '/procedures') return await procedures()
    throw new Error(`unexpected ${path}`)
  })
}

async function mountPanel() {
  const w = await mountSuspended(PerformedProceduresPanel, { props: { appointment } })
  await flushPromises()
  return w
}

beforeEach(() => {
  fetchMock.mockReset()
  toastAdd.mockReset()
  mockApi(async () => ({ data: catalog, meta: { page: 1, page_size: 20, total: 2 } }))
})

describe('PerformedProceduresPanel — busca no catálogo', () => {
  it('não busca nada antes de focar o campo', async () => {
    const w = await mountPanel()
    expect(catalogCalls()).toHaveLength(0)
    expect(w.find('[data-testid="performed-list"]').exists()).toBe(false)
  })

  it('ao focar, mostra a primeira página do catálogo sem texto', async () => {
    const w = await mountPanel()
    await w.find('[data-testid="performed-search"]').trigger('focus')
    await flushPromises()

    expect(catalogCalls()).toHaveLength(1)
    expect(catalogCalls()[0]![1]!.query).toMatchObject({ q: undefined, page: 1 })
    expect(w.findAll('[data-testid="performed-option"]').map(o => o.text())).toEqual(['Limpeza', 'Restauração'])
  })

  it('mostra Carregando enquanto a API não responde', async () => {
    let release: (v: unknown) => void = () => {}
    mockApi(() => new Promise((resolve) => {
      release = resolve
    }))
    const w = await mountPanel()
    await w.find('[data-testid="performed-search"]').trigger('focus')
    await flushPromises()

    expect(w.find('[data-testid="performed-loading"]').text()).toContain('Carregando')
    release({ data: catalog, meta: { page: 1, page_size: 20, total: 2 } })
    await flushPromises()
    expect(w.find('[data-testid="performed-loading"]').exists()).toBe(false)
    expect(w.findAll('[data-testid="performed-option"]')).toHaveLength(2)
  })

  it('filtra conforme digita', async () => {
    const w = await mountPanel()
    const input = w.find('[data-testid="performed-search"]')
    await input.trigger('focus')
    await flushPromises()
    await input.setValue('lim')
    await debounce()
    await flushPromises()

    expect(catalogCalls()).toHaveLength(2)
    expect(catalogCalls()[1]![1]!.query).toMatchObject({ q: 'lim', page: 1 })
  })

  it('rola a lista até a área visível', async () => {
    const scroll = vi.fn()
    const original = HTMLElement.prototype.scrollIntoView
    HTMLElement.prototype.scrollIntoView = scroll
    try {
      const w = await mountPanel()
      await w.find('[data-testid="performed-search"]').trigger('focus')
      await flushPromises()
      expect(scroll).toHaveBeenCalledWith({ block: 'nearest' })
    } finally {
      HTMLElement.prototype.scrollIntoView = original
    }
  })

  it('erro da API vira toast e a lista mostra vazio', async () => {
    mockApi(async () => {
      throw new ApiError(500, 'internal', 'Falha no servidor')
    })
    const w = await mountPanel()
    await w.find('[data-testid="performed-search"]').trigger('focus')
    await flushPromises()

    expect(toastAdd).toHaveBeenCalledWith(expect.objectContaining({
      title: 'Não foi possível carregar o catálogo', description: 'Falha no servidor', color: 'error'
    }))
    expect(w.text()).toContain('Nenhum procedimento encontrado.')
  })

  it('ao adicionar, limpa o campo, fecha a lista e libera salvar', async () => {
    const w = await mountPanel()
    const input = w.find('[data-testid="performed-search"]')
    await input.trigger('focus')
    await flushPromises()
    await w.findAll('[data-testid="performed-option"]')[1]!.trigger('click')
    await flushPromises()

    expect((input.element as HTMLInputElement).value).toBe('')
    expect(w.find('[data-testid="performed-list"]').exists()).toBe(false)
    expect(w.find('[data-testid="performed-row"]').text()).toContain('Restauração')
    expect(w.find('[data-testid="performed-save"]').exists()).toBe(true)
  })

  it('Esc e toque fora fecham a lista', async () => {
    const w = await mountPanel()
    const input = w.find('[data-testid="performed-search"]')
    await input.trigger('focus')
    await flushPromises()
    await input.trigger('keydown', { key: 'Escape' })
    expect(w.find('[data-testid="performed-list"]').exists()).toBe(false)

    await input.trigger('focus')
    await flushPromises()
    expect(w.find('[data-testid="performed-list"]').exists()).toBe(true)
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    await flushPromises()
    expect(w.find('[data-testid="performed-list"]').exists()).toBe(false)
  })
})
