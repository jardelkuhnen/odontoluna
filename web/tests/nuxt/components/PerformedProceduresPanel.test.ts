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

// JBK-157: sessão do plano registrada ou desfeita no PlanSessionPanel; o
// AppointmentModal chama reload() e a lista acompanha sem perder edição.
describe('PerformedProceduresPanel — reload após sessão do plano', () => {
  type Row = { id: string, procedure_id: string, procedure_name: string, quantity: number, plan_item_id: string | null }
  const planRow: Row = { id: 'pp1', procedure_id: 'p9', procedure_name: 'Manutenção ortodôntica', quantity: 1, plan_item_id: 'i1' }
  const savedManual: Row = { id: 'pp2', procedure_id: 'p1', procedure_name: 'Limpeza', quantity: 1, plan_item_id: null }
  let rows: Row[] = []
  let pending: Promise<void> | null = null

  beforeEach(() => {
    rows = []
    pending = null
    fetchMock.mockImplementation(async (path) => {
      if (path === '/appointments/a1/procedures') {
        if (pending) await pending
        return { data: rows }
      }
      if (path === '/procedures') return { data: catalog, meta: { page: 1, page_size: 20, total: 2 } }
      throw new Error(`unexpected ${path}`)
    })
  })

  type Exposed = { reload: () => Promise<void>, isDirty: boolean }
  const vm = (w: Awaited<ReturnType<typeof mountPanel>>) => w.vm as unknown as Exposed
  const planNames = (w: Awaited<ReturnType<typeof mountPanel>>) =>
    w.findAll('[data-testid="performed-plan-row"]').map(r => r.text())
  const manualNames = (w: Awaited<ReturnType<typeof mountPanel>>) =>
    w.findAll('[data-testid="performed-row"]').map(r => r.text())

  it('sessão registrada aparece na lista e some ao desfazer', async () => {
    const w = await mountPanel()
    expect(planNames(w)).toEqual([])

    rows = [planRow]
    await vm(w).reload()
    await flushPromises()
    expect(planNames(w)).toEqual([expect.stringContaining('Manutenção ortodôntica')])

    rows = []
    await vm(w).reload()
    await flushPromises()
    expect(planNames(w)).toEqual([])
    expect(w.text()).toContain('Nenhum procedimento lançado.')
  })

  it('sem edição pendente, também atualiza as linhas manuais gravadas', async () => {
    const w = await mountPanel()
    rows = [planRow, savedManual]
    await vm(w).reload()
    await flushPromises()

    expect(manualNames(w)).toEqual([expect.stringContaining('Limpeza')])
    expect(vm(w).isDirty).toBe(false)
    expect(w.find('[data-testid="performed-save"]').exists()).toBe(false)
  })

  it('com linha manual não salva, troca só as linhas do plano e mantém a edição', async () => {
    const w = await mountPanel()
    await w.find('[data-testid="performed-search"]').trigger('focus')
    await flushPromises()
    await w.findAll('[data-testid="performed-option"]')[1]!.trigger('click')
    await flushPromises()
    expect(vm(w).isDirty).toBe(true)

    rows = [planRow, savedManual]
    await vm(w).reload()
    await flushPromises()

    expect(planNames(w)).toEqual([expect.stringContaining('Manutenção ortodôntica')])
    expect(manualNames(w)).toEqual([expect.stringContaining('Restauração')])
    expect(vm(w).isDirty).toBe(true)
    expect(w.find('[data-testid="performed-save"]').exists()).toBe(true)
  })

  it('não troca a lista pelo esqueleto enquanto recarrega', async () => {
    rows = [savedManual]
    const w = await mountPanel()
    let release: () => void = () => {}
    pending = new Promise((resolve) => {
      release = resolve
    })
    rows = [planRow, savedManual]
    const done = vm(w).reload()
    await flushPromises()

    expect(w.findComponent({ name: 'USkeleton' }).exists()).toBe(false)
    expect(manualNames(w)).toEqual([expect.stringContaining('Limpeza')])
    release()
    await done
    await flushPromises()
    expect(planNames(w)).toHaveLength(1)
  })

  it('carga inicial (sem reload) mostra o esqueleto até a API responder', async () => {
    let release: () => void = () => {}
    pending = new Promise((resolve) => {
      release = resolve
    })
    const w = await mountSuspended(PerformedProceduresPanel, { props: { appointment } })
    await flushPromises()
    expect(w.findComponent({ name: 'USkeleton' }).exists()).toBe(true)

    release()
    await flushPromises()
    expect(w.findComponent({ name: 'USkeleton' }).exists()).toBe(false)
  })

  it('mudança da consulta (sem reload) mostra o esqueleto, recarrega tudo e descarta a edição em memória', async () => {
    const w = await mountPanel()
    await w.find('[data-testid="performed-search"]').trigger('focus')
    await flushPromises()
    await w.findAll('[data-testid="performed-option"]')[1]!.trigger('click')
    await flushPromises()
    expect(vm(w).isDirty).toBe(true)

    rows = [savedManual]
    let release: () => void = () => {}
    pending = new Promise((resolve) => {
      release = resolve
    })
    await w.setProps({ appointment: { ...appointment, status: 'checked_in' } })
    await flushPromises()
    expect(w.findComponent({ name: 'USkeleton' }).exists()).toBe(true)
    release()
    await flushPromises()

    expect(manualNames(w)).toEqual([expect.stringContaining('Limpeza')])
    expect(vm(w).isDirty).toBe(false)
  })

  it('erro ao recarregar mostra a mensagem e mantém as linhas', async () => {
    rows = [savedManual]
    const w = await mountPanel()
    fetchMock.mockImplementation(async () => {
      throw new ApiError(500, 'internal', 'Falha no servidor')
    })
    await vm(w).reload()
    await flushPromises()

    expect(w.text()).toContain('Falha no servidor')
    expect(manualNames(w)).toEqual([expect.stringContaining('Limpeza')])
  })
})
