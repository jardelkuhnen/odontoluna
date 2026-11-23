import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import PatientPage from '~/pages/patients/[id].vue'
import type { User } from '~/types/api'

// JBK-156: a ficha aberta da consulta (?appointment=) não perde a consulta ao
// trocar de aba e oferece a volta direta para ela na agenda.
type Call = [string, { method?: string }?]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

const patient = {
  id: 'p1', full_name: 'Maria Silva', social_name: null, cpf: null, birth_date: null, phone: null, email: null,
  status: 'active', archived_at: null, created_at: '2026-10-01T00:00:00Z', updated_at: '2026-10-01T00:00:00Z'
}

function mockApi() {
  fetchMock.mockImplementation(async (path) => {
    if (path === '/patients/p1') return { data: patient }
    if (path === '/patients/p1/anamnesis') return { data: null }
    return { data: [], meta: { page: 1, page_size: 20, total: 0 } }
  })
}

const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()!.unmount()
})

// Os cartões têm testes próprios; aqui só importa a navegação da ficha.
const stubs = Object.fromEntries([
  'PersonalInfoCard', 'ContactInfoCard', 'NextAppointmentCard', 'PatientAppointmentsCard', 'PatientNotesCard',
  'PatientPlansCard', 'PatientQuotesCard', 'PatientVisitChargesCard', 'PatientPaymentsCard', 'PatientDocuments'
].map(name => [name, true]))

async function mount(route: string, role: User['role'] = 'dentist') {
  useState<Partial<User> | null>('auth:user').value = { id: 'u1', role }
  const w = await mountSuspended(PatientPage, { route, global: { stubs } })
  mounted.push(w)
  await flushPromises()
  return w
}

const route = () => useRouter().currentRoute.value

async function clickTab(w: Awaited<ReturnType<typeof mount>>, label: string) {
  await w.findAll('[role=tab]').find(t => t.text() === label)!.trigger('click')
  await flushPromises()
}

beforeEach(() => {
  vi.restoreAllMocks()
  fetchMock.mockReset()
  mockApi()
})

describe('Ficha aberta da consulta', () => {
  it('Odontograma → Resumo → Odontograma mantém a consulta na URL', async () => {
    const w = await mount('/patients/p1?tab=odontogram&appointment=a1')
    await clickTab(w, 'Resumo')
    await vi.waitFor(() => expect(route().query).toEqual({ appointment: 'a1' }))
    await clickTab(w, 'Odontograma')
    await vi.waitFor(() => expect(route().query).toEqual({ appointment: 'a1', tab: 'odontogram' }))
  })

  it('Documentos também mantém a consulta', async () => {
    const w = await mount('/patients/p1?tab=odontogram&appointment=a1')
    await clickTab(w, 'Documentos')
    await vi.waitFor(() => expect(route().query).toEqual({ appointment: 'a1', tab: 'documents' }))
  })

  it('banner do odontograma leva de volta para a consulta na agenda', async () => {
    const w = await mount('/patients/p1?tab=odontogram&appointment=a1')
    const back = w.find('[data-testid="back-to-appointment"]')
    expect(back.text()).toContain('Voltar para a consulta')
    expect(back.attributes('href')).toBe('/agenda?appointment=a1')
  })

  it('recepção também vê a volta para a consulta, sem o aviso de registro', async () => {
    const w = await mount('/patients/p1?tab=odontogram&appointment=a1', 'reception')
    const banner = w.find('[data-testid="origin-appointment"]')
    expect(banner.text()).not.toContain('ficam registradas')
    expect(banner.find('[data-testid="back-to-appointment"]').exists()).toBe(true)
  })

  it('botão Voltar do cabeçalho vai para a consulta na agenda', async () => {
    const w = await mount('/patients/p1?tab=odontogram&appointment=a1')
    const push = vi.spyOn(useRouter(), 'push').mockResolvedValue(undefined)
    await w.find('button[aria-label="Voltar para a consulta"]').trigger('click')
    expect(push).toHaveBeenCalledWith('/agenda?appointment=a1')
  })
})

describe('Ficha sem consulta', () => {
  it('Resumo limpa a query e não há banner', async () => {
    const w = await mount('/patients/p1?tab=odontogram')
    expect(w.find('[data-testid="origin-appointment"]').exists()).toBe(false)
    await clickTab(w, 'Resumo')
    await vi.waitFor(() => expect(route().query).toEqual({}))
  })

  it('botão Voltar vai para a lista de pacientes', async () => {
    const w = await mount('/patients/p1')
    const push = vi.spyOn(useRouter(), 'push').mockResolvedValue(undefined)
    await w.find('button[aria-label="Voltar para pacientes"]').trigger('click')
    expect(push).toHaveBeenCalledWith('/patients')
  })
})
