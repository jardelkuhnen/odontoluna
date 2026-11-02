import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import CompleteAppointmentModal from '~/components/agenda/CompleteAppointmentModal.vue'
import { ApiError } from '~/composables/useApi'
import type { Appointment } from '~/types/api'

type Call = [string, { method?: string, body?: Record<string, unknown> }?]
const { fetchMock, toastAdd } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(),
  toastAdd: vi.fn()
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))

const appointment = {
  id: 'a1', patient_name: 'Maria da Silva', dentist_name: 'Dra. Ana', status: 'in_treatment',
  starts_at: '2026-11-01T17:00:00Z', ends_at: '2026-11-01T17:30:00Z'
} as Appointment

// Sem canvas no ambiente de teste: o campo vira um botão que "assina" ao clique.
const PadStub = defineComponent({
  emits: ['update:empty'],
  setup(_, { emit, expose }) {
    expose({ clear: () => emit('update:empty', true), toPng: () => 'data:image/png;base64,QUJD' })
    return () => h('button', { 'data-testid': 'pad-stub', 'onClick': () => emit('update:empty', false) })
  }
})

const statusCall = () => fetchMock.mock.calls.find(([p]) => p === '/appointments/a1/status')

function mockApi(status: () => Promise<unknown>) {
  fetchMock.mockImplementation(async (path) => {
    if (path === '/appointments/a1/status') return await status()
    if (path === '/clinic') return { data: { id: 'c1', trade_name: 'Clínica Sorriso' } }
    if (path === '/appointments/a1/procedures') {
      return { data: [{ id: 'l1', procedure_name: 'Limpeza', quantity: 1 }] }
    }
    if (path === '/materials') return { data: [], meta: { page: 1, page_size: 100, total: 0 } }
    return { data: [] }
  })
}

// A tela de assinatura e o modal vão para o body: desmonta ao fim de cada teste.
const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()!.unmount()
})

const mount = async () => {
  const w = await mountSuspended(CompleteAppointmentModal, {
    props: { open: true, appointment },
    global: { stubs: { SignaturePad: PadStub } }
  })
  mounted.push(w)
  await flushPromises()
  return w
}
const screen = () => document.body.querySelector('[data-testid="signature-screen"]')
const click = async (testid: string) => {
  document.body.querySelector<HTMLElement>(`[data-testid="${testid}"]`)!.click()
  await flushPromises()
}

beforeEach(() => {
  fetchMock.mockReset()
  toastAdd.mockReset()
})

describe('CompleteAppointmentModal — assinatura do termo', () => {
  it('Continuar abre a tela de assinatura sem concluir ainda', async () => {
    mockApi(async () => ({ data: { ...appointment, status: 'completed' } }))
    await mount()
    expect(screen()).toBeNull()

    await click('complete-confirm')
    expect(screen()).not.toBeNull()
    expect(document.body.textContent).toContain('Clínica Sorriso')
    expect(document.body.textContent).toContain('Limpeza')
    expect(statusCall()).toBeUndefined()
  })

  it('Concluir sem assinatura conclui a consulta sem o termo', async () => {
    mockApi(async () => ({ data: { ...appointment, status: 'completed', signed: false } }))
    const w = await mount()
    await click('complete-confirm')
    await click('signature-skip')

    const [, opts] = statusCall()!
    expect(opts!.body).toEqual({ status: 'completed' })
    expect(w.emitted('completed')).toHaveLength(1)
    expect(w.emitted('update:open')).toEqual([[false]])
  })

  it('Confirmar assinatura conclui com as orientações e o PNG', async () => {
    mockApi(async () => ({ data: { ...appointment, status: 'completed', signed: true } }))
    const w = await mount()
    await click('complete-confirm')
    const guidance = document.body.querySelector<HTMLTextAreaElement>('[data-testid="signature-guidance"]')!
    guidance.value = 'Evitar frio'
    guidance.dispatchEvent(new Event('input'))
    await click('pad-stub')
    await click('signature-consent')
    await click('signature-confirm')

    expect(statusCall()![1]!.body).toEqual({
      status: 'completed', signature: { guidance: 'Evitar frio', image: 'QUJD', consent: true }
    })
    expect(w.emitted('completed')).toHaveLength(1)
  })

  it('erro da API volta na própria tela e a consulta continua sem concluir', async () => {
    mockApi(async () => {
      throw new ApiError(422, 'validation_error', 'Dados inválidos', { 'signature.image': 'Assinatura inválida' })
    })
    const w = await mount()
    await click('complete-confirm')
    await click('signature-skip')

    expect(screen()).not.toBeNull()
    expect(document.body.querySelector('[data-testid="signature-error"]')?.textContent).toContain('Assinatura inválida')
    expect(w.emitted('completed')).toBeUndefined()
  })

  it('Voltar da tela de assinatura retorna aos materiais', async () => {
    mockApi(async () => ({ data: appointment }))
    await mount()
    await click('complete-confirm')
    await click('signature-back')
    expect(screen()).toBeNull()
    expect(document.body.querySelector('[data-testid="complete-modal"]')).not.toBeNull()
  })
})
