import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import AgendaPage from '~/pages/agenda.vue'
import { ApiError } from '~/composables/useApi'
import type { Appointment, User } from '~/types/api'

// JBK-156: `/agenda?appointment=<id>` abre a consulta direto (volta da ficha).
type Call = [string, { method?: string, query?: Record<string, unknown> }?]
const { fetchMock, toastAdd } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(),
  toastAdd: vi.fn()
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))

const base: Appointment = {
  id: 'a1', patient_id: 'p1', patient_name: 'Maria Silva', dentist_id: 'd1', dentist_name: 'Dra. Ana',
  room_id: 'r1', room_name: 'Sala 1', starts_at: '2026-10-17T17:00:00Z', ends_at: '2026-10-17T17:45:00Z',
  status: 'scheduled', status_changed_at: '2026-10-01T00:00:00Z', reason: null, cancellation_reason: null,
  treatment_plan_id: null, maintenance: false, signed: false, signature_document_id: null,
  created_at: '2026-10-01T00:00:00Z', updated_at: '2026-10-01T00:00:00Z'
}
const inWeek = base
const outside: Appointment = {
  ...base, id: 'a9', patient_name: 'João Souza', starts_at: '2026-11-04T13:00:00Z', ends_at: '2026-11-04T13:30:00Z'
}

let getResult: (id: string) => Promise<unknown>

function mockApi() {
  fetchMock.mockImplementation(async (path) => {
    if (path === '/appointments') return { data: [inWeek] }
    if (path === '/rooms') return { data: [{ id: 'r1', name: 'Sala 1', color: '#3B82F6' }] }
    if (path === '/professionals') return { data: [{ id: 'd1', name: 'Dra. Ana' }] }
    const m = /^\/appointments\/([^/]+)$/.exec(path)
    if (m) return await getResult(m[1]!)
    if (path.endsWith('/anamnesis')) return { data: null }
    return { data: [] }
  })
}

const getCalls = () => fetchMock.mock.calls.filter(([p]) => /^\/appointments\/[^/]+$/.test(p)).map(([p]) => p)

// O modal vai para o body: desmonta ao fim de cada teste.
const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()!.unmount()
})

async function mount(route: string, role: User['role'] = 'dentist') {
  useState<Partial<User> | null>('auth:user').value = { id: 'u1', role }
  const w = await mountSuspended(AgendaPage, { route })
  mounted.push(w)
  await flushPromises()
  return w
}

const dialog = () => document.body.querySelector<HTMLElement>('[role="dialog"]')
const currentQuery = () => useRouter().currentRoute.value.query

beforeEach(() => {
  vi.restoreAllMocks()
  fetchMock.mockReset()
  toastAdd.mockReset()
  getResult = async id => ({ data: id === outside.id ? outside : base })
  mockApi()
})

describe('Agenda com ?appointment', () => {
  it('consulta do período carregado: abre o modal sem buscar de novo', async () => {
    // `view=week` é o padrão e sairia da URL se a agenda fosse reescrita.
    await mount('/agenda?view=week&date=2026-10-17&appointment=a1')
    expect(dialog()?.textContent).toContain('Maria Silva')
    expect(getCalls()).toEqual([])
    await flushPromises()
    expect(currentQuery()).toEqual({ view: 'week', date: '2026-10-17', appointment: 'a1' })
  })

  it('consulta fora do período: busca pelo id, vai para o dia dela e abre o modal', async () => {
    await mount('/agenda?date=2026-10-17&view=day&room=r1&appointment=a9')
    expect(getCalls()).toEqual(['/appointments/a9'])
    expect(dialog()?.textContent).toContain('João Souza')
    await vi.waitFor(() => expect(currentQuery()).toEqual({ view: 'day', date: '2026-11-04', room: 'r1', appointment: 'a9' }))
  })

  it('fechar o modal tira o parâmetro e mantém o resto da agenda', async () => {
    await mount('/agenda?date=2026-10-17&appointment=a1')
    const close = [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')]
      .find(b => b.textContent?.trim() === 'Fechar')!
    close.click()
    await flushPromises()
    await vi.waitFor(() => expect(currentQuery().appointment).toBeUndefined())
    expect(currentQuery()).toEqual({ date: '2026-10-17' })
  })

  it('consulta inexistente (ou de outra clínica): avisa e tira o parâmetro', async () => {
    getResult = async () => {
      throw new ApiError(404, 'not_found', 'Não encontrado')
    }
    await mount('/agenda?date=2026-10-17&appointment=zz')
    expect(dialog()).toBeNull()
    expect(toastAdd).toHaveBeenCalledWith({
      title: 'Consulta não encontrada', description: 'A consulta não existe ou não pertence a esta clínica.', color: 'warning'
    })
    await vi.waitFor(() => expect(currentQuery()).toEqual({ date: '2026-10-17' }))
  })

  it('erro que não é 404: não repete o aviso do useApi, só tira o parâmetro', async () => {
    getResult = async () => {
      throw new ApiError(500, 'internal', 'Erro interno')
    }
    await mount('/agenda?date=2026-10-17&appointment=zz')
    expect(dialog()).toBeNull()
    expect(toastAdd).not.toHaveBeenCalledWith(expect.objectContaining({ title: 'Consulta não encontrada' }))
    await vi.waitFor(() => expect(currentQuery()).toEqual({ date: '2026-10-17' }))
  })

  it('sem o parâmetro: nenhum modal', async () => {
    await mount('/agenda?date=2026-10-17')
    expect(dialog()).toBeNull()
    expect(getCalls()).toEqual([])
  })

  // JBK-169: visão, dia e filtros reescrevem a query; o modal aberto continua na URL.
  it('mudar a visão com o modal aberto mantém ?appointment e o modal', async () => {
    const w = await mount('/agenda?date=2026-10-17&appointment=a1')
    w.findComponent({ name: 'SegmentedControl' }).vm.$emit('update:modelValue', 'day')
    await flushPromises()
    await vi.waitFor(() => expect(currentQuery()).toEqual({ view: 'day', date: '2026-10-17', appointment: 'a1' }))
    expect(dialog()?.textContent).toContain('Maria Silva')
  })

  it('mudar o filtro ou o dia com o modal aberto mantém ?appointment', async () => {
    const w = await mount('/agenda?date=2026-10-17&appointment=a1')
    // O primeiro USelect é "Filtrar por sala".
    const room = w.findAllComponents({ name: 'USelect' })[0]!
    room.vm.$emit('update:modelValue', 'r1')
    await flushPromises()
    await vi.waitFor(() => expect(currentQuery()).toEqual({ date: '2026-10-17', room: 'r1', appointment: 'a1' }))

    await w.find('button[aria-label="Próxima semana"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(currentQuery()).toEqual({ date: '2026-10-24', room: 'r1', appointment: 'a1' }))
    expect(dialog()?.textContent).toContain('Maria Silva')
  })

  it('sem modal aberto, mudar a visão não inventa ?appointment', async () => {
    const w = await mount('/agenda?date=2026-10-17')
    w.findComponent({ name: 'SegmentedControl' }).vm.$emit('update:modelValue', 'day')
    await flushPromises()
    await vi.waitFor(() => expect(currentQuery()).toEqual({ view: 'day', date: '2026-10-17' }))
  })

  it('parâmetro novo com a agenda aberta: abre a outra consulta', async () => {
    await mount('/agenda?date=2026-10-17')
    await useRouter().replace({ query: { date: '2026-10-17', appointment: 'a9' } })
    await flushPromises()
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('João Souza'))
  })
})
