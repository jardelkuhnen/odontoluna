import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import AppointmentModal from '~/components/agenda/AppointmentModal.vue'
import { ApiError } from '~/composables/useApi'
import type { Appointment, AppointmentStatus } from '~/types/api'

// JBK-155: o "Salvar" do rodapé e o "Concluir" gravam a nota da visita e os
// procedimentos que ficaram pendentes; fechar com pendência pede confirmação.

type Opts = { method?: string, body?: Record<string, unknown> }
type Call = [string, Opts?]
const { fetchMock, toastAdd } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(),
  toastAdd: vi.fn()
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))
// Dentista: vê a nota da visita e os procedimentos.
mockNuxtImport('useAuth', () => () => ({
  hasRole: () => true,
  accessToken: { value: 'token' },
  refresh: async () => false,
  logout: async () => {}
}))

const appointment = {
  id: 'a1', patient_id: 'pt1', patient_name: 'Maria da Silva', room_id: 'r1', dentist_id: 'd1',
  dentist_name: 'Dra. Ana', status: 'in_treatment', reason: '', signed: false,
  starts_at: '2026-11-01T17:00:00Z', ends_at: '2026-11-01T17:30:00Z'
} as unknown as Appointment

interface Api {
  savedNote?: string | null
  noteError?: ApiError
  proceduresError?: ApiError
  updateError?: ApiError
  /** Linhas de sessão do plano gravadas pela API (JBK-157); mutável no teste. */
  planRows?: { id: string, procedure_id: string, procedure_name: string, quantity: number, plan_item_id: string }[]
}

/** Rotas da API usadas pelo modal; `calls` guarda método e corpo em ordem. */
function mockApi(api: Api = {}) {
  let performed: { procedure_id: string, quantity: number }[] = []
  fetchMock.mockImplementation(async (path, opts) => {
    const method = opts?.method ?? 'GET'
    if (path === '/appointments/a1/note') {
      if (method === 'GET') {
        return { data: api.savedNote ? { body: api.savedNote, author_name: 'Dra. Ana', updated_at: '2026-11-01T17:10:00Z' } : null }
      }
      if (api.noteError) throw api.noteError
      return { data: { body: opts!.body!.body, author_name: 'Dra. Ana', updated_at: '2026-11-01T17:20:00Z' } }
    }
    if (path === '/appointments/a1/procedures') {
      if (method === 'PUT') {
        if (api.proceduresError) throw api.proceduresError
        performed = opts!.body!.items as typeof performed
      }
      return {
        data: [...(api.planRows ?? []), ...performed.map((p, i) => ({
          id: `pp${i}`, procedure_id: p.procedure_id, procedure_name: 'Limpeza', quantity: p.quantity, plan_item_id: null
        }))]
      }
    }
    if (path === '/procedures') return { data: [{ id: 'p1', name: 'Limpeza' }], meta: { page: 1, page_size: 20, total: 1 } }
    if (path === '/appointments/a1/materials') {
      // A baixa prevista sai dos procedimentos gravados: vazia até gravar.
      return { data: performed.length ? [{ material_id: 'm1', material_name: 'Luva', unit: 'un', quantity: 2 }] : [] }
    }
    if (path === '/materials') return { data: [], meta: { page: 1, page_size: 100, total: 0 } }
    if (path === '/appointments' && method === 'POST') return { data: appointment }
    if (path === '/appointments/a1' && method === 'PUT') {
      if (api.updateError) throw api.updateError
      return { data: appointment }
    }
    return { data: [] }
  })
}

const calls = () => fetchMock.mock.calls.map(([path, opts]) => `${opts?.method ?? 'GET'} ${path}`)
const writes = () => calls().filter(c => !c.startsWith('GET'))

const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()!.unmount()
})

/** PlanSessionPanel de mentira: o botão emite `changed` como o real faz após a API. */
const FakePlanSessionPanel = defineComponent({
  emits: ['changed'],
  setup: (_, { emit }) => () => h('button', { 'type': 'button', 'data-testid': 'fake-session', 'onClick': () => emit('changed') })
})

async function mount(status: AppointmentStatus = 'in_treatment', planSession: unknown = true) {
  const w = await mountSuspended(AppointmentModal, {
    props: {
      open: true,
      appointment: { ...appointment, status },
      rooms: [{ id: 'r1', name: 'Sala 1' }],
      professionals: [{ id: 'd1', name: 'Dra. Ana', color: '#000' }]
    } as never,
    global: { stubs: { PlanSessionPanel: planSession as never, AppointmentSignature: true } }
  })
  mounted.push(w)
  await flushPromises()
  return w
}

/** Criação: sem consulta, não há nota nem procedimentos. */
async function mountNew() {
  const w = await mountSuspended(AppointmentModal, {
    props: {
      open: true,
      preset: { patientId: 'pt1', date: '2026-11-02', start: '10:00', end: '10:30', roomId: 'r1', dentistId: 'd1', reason: '' },
      lockedPatient: { id: 'pt1', full_name: 'Maria da Silva', social_name: null },
      rooms: [{ id: 'r1', name: 'Sala 1' }],
      professionals: [{ id: 'd1', name: 'Dra. Ana', color: '#000' }]
    } as never
  })
  mounted.push(w)
  await flushPromises()
  return w
}

const $ = <T extends Element = HTMLElement>(sel: string) => document.body.querySelector<T>(sel)
const button = (text: string) =>
  [...document.body.querySelectorAll<HTMLButtonElement>('button')].find(b => b.textContent?.trim() === text)
async function click(el: HTMLElement | null | undefined) {
  el!.click()
  await flushPromises()
}

async function typeNote(text: string) {
  const area = $<HTMLTextAreaElement>('textarea[aria-label="Nota da visita"]')!
  area.value = text
  area.dispatchEvent(new Event('input'))
  await flushPromises()
}

async function addProcedure() {
  const search = $<HTMLInputElement>('[data-testid="performed-search"] input, input[data-testid="performed-search"]')!
  search.dispatchEvent(new Event('focus'))
  await flushPromises()
  await click($('[data-testid="performed-option"]'))
}

async function submit() {
  $<HTMLFormElement>('#appointment-form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await flushPromises()
}

beforeEach(() => {
  fetchMock.mockReset()
  toastAdd.mockReset()
  mockApi()
})

describe('AppointmentModal — Salvar grava nota e procedimentos pendentes', () => {
  it('nota digitada sem "Salvar nota" é gravada antes de atualizar a consulta e fechar', async () => {
    const w = await mount()
    await typeNote('Dor no 36, restauração')
    await submit()

    expect(writes()).toEqual(['PUT /appointments/a1/note', 'PUT /appointments/a1'])
    expect(fetchMock.mock.calls.find(([p, o]) => p === '/appointments/a1/note' && o?.method === 'PUT')![1]!.body)
      .toEqual({ body: 'Dor no 36, restauração' })
    expect(w.emitted('update:open')).toEqual([[false]])
    expect(w.emitted('saved')).toHaveLength(1)
  })

  it('procedimento adicionado sem "Salvar procedimentos" é gravado antes de fechar', async () => {
    const w = await mount()
    await addProcedure()
    await submit()

    expect(writes()).toEqual(['PUT /appointments/a1/procedures', 'PUT /appointments/a1'])
    expect(fetchMock.mock.calls.find(([p, o]) => p === '/appointments/a1/procedures' && o?.method === 'PUT')![1]!.body)
      .toEqual({ items: [{ procedure_id: 'p1', quantity: 1 }] })
    expect(w.emitted('update:open')).toEqual([[false]])
  })

  it('sem pendência, só atualiza a consulta', async () => {
    const w = await mount()
    await submit()
    expect(writes()).toEqual(['PUT /appointments/a1'])
    expect(w.emitted('update:open')).toEqual([[false]])
  })

  it('nota já salva e não alterada não é regravada', async () => {
    mockApi({ savedNote: 'Nota antiga' })
    await mount()
    await submit()
    expect(writes()).toEqual(['PUT /appointments/a1'])
  })

  it('nota só com espaços não conta como pendência', async () => {
    const w = await mount()
    await typeNote('   ')
    await submit()
    expect(writes()).toEqual(['PUT /appointments/a1'])
    expect(w.emitted('update:open')).toEqual([[false]])
  })

  it('erro da API na nota mantém o modal aberto, mostra o erro e não atualiza a consulta', async () => {
    mockApi({ noteError: new ApiError(422, 'validation_error', 'Dados inválidos', { body: 'Nota muito longa' }) })
    const w = await mount()
    await typeNote('Texto')
    await submit()

    expect(writes()).toEqual(['PUT /appointments/a1/note'])
    expect(w.emitted('update:open')).toBeUndefined()
    expect(w.emitted('saved')).toBeUndefined()
    expect(document.body.textContent).toContain('Nota muito longa')
    expect(document.body.textContent).toContain('Não foi possível salvar a nota da visita ou os procedimentos')
  })

  it('erro da API nos procedimentos mantém o modal aberto com a mensagem', async () => {
    mockApi({ proceduresError: new ApiError(409, 'conflict', 'Consulta já concluída') })
    const w = await mount()
    await addProcedure()
    await submit()

    expect(writes()).toEqual(['PUT /appointments/a1/procedures'])
    expect(w.emitted('update:open')).toBeUndefined()
    expect(document.body.textContent).toContain('Consulta já concluída')
  })

  it('quantidade inválida no procedimento bloqueia o salvamento sem chamar a API', async () => {
    const w = await mount()
    await addProcedure()
    const qty = $<HTMLInputElement>('[data-testid="performed-quantity"] input, input[data-testid="performed-quantity"]')!
    qty.value = '0'
    qty.dispatchEvent(new Event('input'))
    await flushPromises()
    await submit()

    expect(writes()).toEqual([])
    expect(w.emitted('update:open')).toBeUndefined()
    expect(document.body.textContent).toContain('Informe uma quantidade maior que zero')
  })

  it('erro ao atualizar a consulta mantém o modal aberto, com a nota já gravada', async () => {
    mockApi({ updateError: new ApiError(422, 'validation_error', 'Horário inválido') })
    const w = await mount()
    await typeNote('Nota')
    await submit()

    expect(writes()).toEqual(['PUT /appointments/a1/note', 'PUT /appointments/a1'])
    expect(w.emitted('update:open')).toBeUndefined()
    expect(document.body.textContent).toContain('Horário inválido')
  })
})

describe('AppointmentModal — Concluir grava as pendências antes da baixa', () => {
  it('procedimento não salvo é gravado e aparece na baixa de estoque do CompleteAppointmentModal', async () => {
    await mount()
    await addProcedure()
    await typeNote('Profilaxia feita')
    await click(button('Concluir'))

    const order = calls()
    const savedAt = order.indexOf('PUT /appointments/a1/procedures')
    expect(savedAt).toBeGreaterThanOrEqual(0)
    expect(order).toContain('PUT /appointments/a1/note')
    expect(order.indexOf('GET /appointments/a1/materials')).toBeGreaterThan(savedAt)
    expect($('[data-testid="complete-modal"]')).not.toBeNull()
    expect($('[data-testid="complete-modal"]')!.textContent).toContain('Luva')
  })

  it('erro ao gravar os procedimentos não abre a conclusão e mostra a mensagem', async () => {
    mockApi({ proceduresError: new ApiError(500, 'internal', 'Falha no servidor') })
    const w = await mount()
    await addProcedure()
    await click(button('Concluir'))

    expect($('[data-testid="complete-modal"]')).toBeNull()
    expect(calls()).not.toContain('GET /appointments/a1/materials')
    expect(document.body.textContent).toContain('Falha no servidor')
    expect(w.emitted('update:open')).toBeUndefined()
    // O botão volta a ficar disponível para tentar de novo.
    expect(button('Concluir')!.disabled).toBe(false)
  })

  it('sem pendência, abre a conclusão direto', async () => {
    await mount()
    await click(button('Concluir'))
    expect(writes()).toEqual([])
    expect($('[data-testid="complete-modal"]')).not.toBeNull()
  })
})

describe('AppointmentModal — fechar com alterações não salvas', () => {
  it('sem pendência, Fechar fecha direto', async () => {
    const w = await mount()
    await click(button('Fechar'))
    expect(w.emitted('update:open')).toEqual([[false]])
  })

  it('com nota pendente, Fechar pede confirmação e Continuar editando mantém o texto', async () => {
    const w = await mount()
    await typeNote('Rascunho')
    await click(button('Fechar'))

    expect(w.emitted('update:open')).toBeUndefined()
    expect($('[data-testid="unsaved-confirm"]')).not.toBeNull()
    await click($('[data-testid="unsaved-keep"]'))
    expect($('[data-testid="unsaved-confirm"]')).toBeNull()
    expect($<HTMLTextAreaElement>('textarea[aria-label="Nota da visita"]')!.value).toBe('Rascunho')
  })

  it('o X do cabeçalho também pede confirmação; Descartar e fechar fecha sem gravar', async () => {
    const w = await mount()
    await addProcedure()
    await click($('button[aria-label="Fechar"]'))

    expect(w.emitted('update:open')).toBeUndefined()
    await click($('[data-testid="unsaved-discard"]'))
    expect(w.emitted('update:open')).toEqual([[false]])
    expect(writes()).toEqual([])
  })

  it('Esc ou clique fora (update:open false do UModal) passam pela confirmação', async () => {
    const w = await mount()
    await typeNote('Rascunho')
    w.findComponent({ name: 'UModal' }).vm.$emit('update:open', false)
    await flushPromises()

    expect(w.emitted('update:open')).toBeUndefined()
    expect($('[data-testid="unsaved-confirm"]')).not.toBeNull()
  })

  it('Salvar e fechar grava as pendências e fecha', async () => {
    const w = await mount()
    await typeNote('Rascunho')
    await click(button('Fechar'))
    await click($('[data-testid="unsaved-save"]'))

    expect(writes()).toEqual(['PUT /appointments/a1/note', 'PUT /appointments/a1'])
    expect(w.emitted('update:open')).toEqual([[false]])
  })

  it('consulta concluída: Salvar e fechar grava só a nota, sem regravar a agenda', async () => {
    const w = await mount('completed')
    await typeNote('Complemento')
    await click(button('Fechar'))
    await click($('[data-testid="unsaved-save"]'))

    expect(writes()).toEqual(['PUT /appointments/a1/note'])
    expect(w.emitted('update:open')).toEqual([[false]])
  })

  it('consulta concluída com erro na nota não fecha', async () => {
    mockApi({ noteError: new ApiError(422, 'validation_error', 'Dados inválidos', { body: 'Inválida' }) })
    const w = await mount('completed')
    await typeNote('Complemento')
    await click(button('Fechar'))
    await click($('[data-testid="unsaved-save"]'))

    expect(w.emitted('update:open')).toBeUndefined()
    expect(document.body.textContent).toContain('Inválida')
  })

  it('ao pedir para fechar, sai do modo de cancelamento da consulta', async () => {
    await mount()
    await click(button('Cancelar consulta'))
    expect(document.body.textContent).toContain('Cancelar a consulta libera o horário')
    await typeNote('Rascunho')
    await click(button('Fechar'))

    expect($('[data-testid="unsaved-confirm"]')).not.toBeNull()
    expect(document.body.textContent).not.toContain('Cancelar a consulta libera o horário')
  })

  it('reabrir pelo UModal (update:open true) repassa o evento', async () => {
    const w = await mount()
    w.findComponent({ name: 'UModal' }).vm.$emit('update:open', true)
    await flushPromises()
    expect(w.emitted('update:open')).toEqual([[true]])
  })

  it('nota acima do limite não chama a API e mantém o modal aberto', async () => {
    const w = await mount()
    await typeNote('a'.repeat(10001))
    await submit()

    expect(writes()).toEqual([])
    expect(w.emitted('update:open')).toBeUndefined()
    expect(document.body.textContent).toContain('Máximo de 10000 caracteres')
  })

  it('Salvar e fechar fica em carregamento enquanto grava e libera depois de erro', async () => {
    let fail: (e: unknown) => void = () => {}
    mockApi()
    const base = fetchMock.getMockImplementation()!
    fetchMock.mockImplementation(async (path, opts) => {
      if (path === '/appointments/a1/note' && opts?.method === 'PUT') {
        return await new Promise((_, reject) => {
          fail = reject
        })
      }
      return await base(path, opts)
    })
    await mount('completed')
    await typeNote('Complemento')
    await click(button('Fechar'))
    const save = () => $<HTMLButtonElement>('[data-testid="unsaved-save"]')!
    await click(save())
    expect(save().disabled).toBe(true)

    fail(new ApiError(422, 'validation_error', 'Dados inválidos', { body: 'Inválida' }))
    await flushPromises()
    expect(save().disabled).toBe(false)
  })
})

describe('AppointmentModal — criação (sem painéis)', () => {
  it('Fechar fecha direto', async () => {
    const w = await mountNew()
    await click(button('Fechar'))
    expect(w.emitted('update:open')).toEqual([[false]])
  })

  it('Salvar cria a consulta sem tentar gravar nota ou procedimentos', async () => {
    const w = await mountNew()
    await submit()
    expect(writes()).toEqual(['POST /appointments'])
    expect(w.emitted('update:open')).toEqual([[false]])
  })
})

describe('AppointmentModal — sessão do plano atualiza os procedimentos realizados', () => {
  it('changed do PlanSessionPanel recarrega a lista e mantém o procedimento manual não salvo', async () => {
    const api: Api = { planRows: [] }
    mockApi(api)
    await mount('in_treatment', FakePlanSessionPanel)
    await addProcedure()
    expect($('[data-testid="performed-plan-row"]')).toBeNull()

    api.planRows = [{ id: 'pp9', procedure_id: 'p9', procedure_name: 'Manutenção ortodôntica', quantity: 1, plan_item_id: 'i1' }]
    await click($('[data-testid="fake-session"]'))

    expect($('[data-testid="performed-plan-row"]')?.textContent).toContain('Manutenção ortodôntica')
    expect(document.body.querySelectorAll('[data-testid="performed-row"]')).toHaveLength(1)
    expect($('[data-testid="performed-save"]')).not.toBeNull()
    expect(writes()).toEqual([])
  })
})
