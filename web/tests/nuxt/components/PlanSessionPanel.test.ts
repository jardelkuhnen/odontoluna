import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import PlanSessionPanel from '~/components/plans/PlanSessionPanel.vue'
import { ApiError } from '~/composables/useApi'
import type { Appointment, PlanSession } from '~/types/api'

// JBK-157: registrar ou desfazer a sessão avisa o modal (`changed`) para a
// lista de "Procedimentos realizados" acompanhar.

const { plansApi, toastAdd } = vi.hoisted(() => ({
  plansApi: {
    list: vi.fn(),
    get: vi.fn(),
    sessions: vi.fn(),
    registerSession: vi.fn(),
    undoSession: vi.fn()
  },
  toastAdd: vi.fn()
}))
mockNuxtImport('useTreatmentPlans', () => () => plansApi)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))

const appointment = { id: 'a1', patient_id: 'pt1', status: 'in_treatment' } as Appointment
const plan = {
  id: 'tp1', number: 1, title: 'Ortodontia', status: 'active',
  items: [{ id: 'i1', description: 'Manutenção', tooth: null, item_type: 'recurring', sessions_done: 0, done: false }]
}
let sessions: PlanSession[] = []

async function mountPanel() {
  const w = await mountSuspended(PlanSessionPanel, { props: { appointment } })
  await flushPromises()
  return w
}

beforeEach(() => {
  vi.clearAllMocks()
  sessions = []
  plansApi.list.mockResolvedValue({ data: [{ id: 'tp1' }], meta: { page: 1, page_size: 20, total: 1 } })
  plansApi.get.mockResolvedValue(plan)
  plansApi.sessions.mockImplementation(async () => sessions)
  plansApi.registerSession.mockImplementation(async () => {
    sessions = [{ id: 's1', item_id: 'i1', appointment_id: 'a1', performed_by: 'u1', performed_at: '2026-11-21T12:00:00Z' }]
  })
  plansApi.undoSession.mockImplementation(async () => {
    sessions = []
  })
})

describe('PlanSessionPanel — avisa quando a sessão muda', () => {
  it('Registrar sessão emite changed depois da API', async () => {
    const w = await mountPanel()
    await w.find('[data-testid="register-session"]').trigger('click')
    await flushPromises()

    expect(plansApi.registerSession).toHaveBeenCalledWith('tp1', 'i1', 'a1')
    expect(w.emitted('changed')).toEqual([[]])
    expect(w.find('[data-testid="undo-session"]').exists()).toBe(true)
  })

  it('Desfazer emite changed depois da API', async () => {
    sessions = [{ id: 's1', item_id: 'i1', appointment_id: 'a1', performed_by: 'u1', performed_at: '2026-11-21T12:00:00Z' }]
    const w = await mountPanel()
    await w.find('[data-testid="undo-session"]').trigger('click')
    await flushPromises()

    expect(plansApi.undoSession).toHaveBeenCalledWith('tp1', 's1')
    expect(w.emitted('changed')).toEqual([[]])
    expect(w.find('[data-testid="register-session"]').exists()).toBe(true)
  })

  it('erro da API não emite changed e mostra a mensagem', async () => {
    plansApi.registerSession.mockRejectedValue(new ApiError(409, 'conflict', 'Consulta não está em atendimento'))
    const w = await mountPanel()
    await w.find('[data-testid="register-session"]').trigger('click')
    await flushPromises()

    expect(w.emitted('changed')).toBeUndefined()
    expect(w.text()).toContain('Consulta não está em atendimento')
  })
})
