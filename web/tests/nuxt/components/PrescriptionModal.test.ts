import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import IssueDocumentMenu from '~/components/documents/IssueDocumentMenu.vue'
import PrescriptionModal from '~/components/documents/PrescriptionModal.vue'
import { ApiError } from '~/composables/useApi'

type Call = [string, { method?: string, body?: Record<string, unknown>, query?: Record<string, unknown> }?]
const { fetchMock, toastAdd } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(),
  toastAdd: vi.fn()
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))

const issued = {
  id: 'r1', patient_id: 'p1', document_id: 'doc1', kind: 'prescription', subtype: 'simple', appointment_id: null,
  dentist_id: 'd1', dentist_name: 'Dra. Mariana', dentist_cro: 'CRO-SP 48123', items: [], notes: '', issued_at: 'z'
}
const professionals = [
  { id: 'd1', name: 'Dra. Mariana', cro: 'CRO-SP 48123' },
  { id: 'd2', name: 'Dr. Paulo', cro: null }
]

const mounted: { unmount: () => void }[] = []
afterEach(() => {
  while (mounted.length) mounted.pop()!.unmount()
})

const issueCall = () => fetchMock.mock.calls.find(([p]) => p === '/patients/p1/prescriptions')

function mockApi(issue: () => Promise<unknown> = async () => ({ data: issued })) {
  fetchMock.mockImplementation(async (path) => {
    if (path === '/patients/p1/prescriptions') return await issue()
    if (path === '/professionals') return { data: professionals }
    if (path === '/documents/doc1/download') return { data: { url: 'https://s/inline', expires_at: 'z' } }
    return { data: [] }
  })
}

const asRole = (role: string | null) => {
  useState('auth:user').value = role ? { id: 'u1', role } : null
}

const mountModal = async () => {
  const w = await mountSuspended(PrescriptionModal, { props: { open: true, patientId: 'p1' } })
  mounted.push(w)
  await flushPromises()
  return w
}
const q = <T extends Element = HTMLElement>(sel: string) => document.body.querySelector<T>(sel)
const qa = (sel: string) => [...document.body.querySelectorAll<HTMLElement>(sel)]
const click = async (testid: string) => {
  q(`[data-testid="${testid}"]`)!.click()
  await flushPromises()
}
const type = async (el: HTMLInputElement | HTMLTextAreaElement, value: string) => {
  el.value = value
  el.dispatchEvent(new Event('input'))
  await flushPromises()
}
const shortcut = (label: string) => qa('[data-testid="prescription-shortcuts"] button').find(b => b.textContent?.trim() === label)!
const inputs = (item: number) => [...qa('[data-testid="prescription-item"]')[item]!.querySelectorAll<HTMLInputElement>('input')]

beforeEach(() => {
  fetchMock.mockReset()
  toastAdd.mockReset()
  asRole('dentist')
  vi.stubGlobal('open', vi.fn(() => ({ opener: 'x', location: { href: '' }, close: vi.fn() })))
})
afterEach(() => {
  vi.unstubAllGlobals()
})

describe('PrescriptionModal', () => {
  it('abre com um item vazio e os atalhos de prescrição', async () => {
    mockApi()
    await mountModal()
    expect(qa('[data-testid="prescription-item"]')).toHaveLength(1)
    expect(qa('[data-testid="prescription-shortcuts"] button').length).toBeGreaterThanOrEqual(8)
    expect(q('[data-testid="prescription-dentist"]')).toBeNull()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('um atalho preenche o item e dá para adicionar item livre', async () => {
    mockApi()
    await mountModal()
    shortcut('Amoxicilina 500 mg').click()
    await flushPromises()
    expect(qa('[data-testid="prescription-item"]')).toHaveLength(1)
    expect(inputs(0).map(i => i.value)).toEqual(['Amoxicilina', '500 mg', '21 cápsulas'])

    await click('prescription-add-item')
    expect(qa('[data-testid="prescription-item"]')).toHaveLength(2)
    expect(inputs(1).map(i => i.value)).toEqual(['', '', ''])
  })

  it('emite com os itens e mostra o botão do PDF', async () => {
    mockApi()
    const w = await mountModal()
    shortcut('Dipirona 500 mg').click()
    await flushPromises()
    const notes = q<HTMLTextAreaElement>('textarea[name="notes"]')!
    await type(notes, '  Evitar álcool ')
    await click('prescription-submit')

    expect(issueCall()![1]!.method).toBe('POST')
    expect(issueCall()![1]!.body).toEqual({
      items: [{
        medication: 'Dipirona sódica', dosage: '500 mg', quantity: '10 comprimidos',
        instructions: 'Tomar 1 comprimido a cada 6 horas, se houver dor ou febre.'
      }],
      notes: 'Evitar álcool'
    })
    expect(w.emitted('issued')).toHaveLength(1)
    expect(toastAdd).toHaveBeenCalledWith(expect.objectContaining({ title: 'Receita emitida', color: 'success' }))
    expect(q('[data-testid="prescription-issued"]')).not.toBeNull()
    expect(q('#prescription-form')).toBeNull()
  })

  it('Ver PDF abre o documento emitido numa aba', async () => {
    mockApi()
    await mountModal()
    shortcut('Dipirona 500 mg').click()
    await flushPromises()
    await click('prescription-submit')

    await click('prescription-open-pdf')
    expect(window.open).toHaveBeenCalledWith('', '_blank')
    const dl = fetchMock.mock.calls.find(([p]) => p === '/documents/doc1/download')!
    expect(dl[1]!.query).toEqual({ disposition: 'inline' })
  })

  it('formulário incompleto mostra os erros por campo e não chama a API', async () => {
    mockApi()
    await mountModal()
    await click('prescription-submit')
    expect(issueCall()).toBeUndefined()
    expect(document.body.textContent).toContain('Campo obrigatório')
    expect(qa('[data-testid="prescription-item"]')).toHaveLength(1)
  })

  it('remover o último item pede ao menos um medicamento', async () => {
    mockApi()
    await mountModal()
    q('[aria-label="Remover item 1"]')!.click()
    await flushPromises()
    expect(qa('[data-testid="prescription-item"]')).toHaveLength(0)
    await click('prescription-submit')
    expect(document.body.textContent).toContain('Informe ao menos um medicamento')
    expect(issueCall()).toBeUndefined()
  })

  it('o limite de itens desabilita atalhos e "adicionar"', async () => {
    mockApi()
    await mountModal()
    for (let i = 0; i < PRESCRIPTION_MAX_ITEMS - 1; i++) await click('prescription-add-item')
    expect(qa('[data-testid="prescription-item"]')).toHaveLength(PRESCRIPTION_MAX_ITEMS)
    expect(q<HTMLButtonElement>('[data-testid="prescription-add-item"]')!.disabled).toBe(true)
    expect(shortcut('Dipirona 500 mg').hasAttribute('disabled')).toBe(true)
  })

  it('dentista sem CRO: a mensagem clara da API aparece e nada é emitido', async () => {
    mockApi(async () => {
      throw new ApiError(422, 'dentist_without_cro', 'O dentista não tem CRO cadastrado. Cadastre o CRO em Equipe antes de emitir.')
    })
    const w = await mountModal()
    shortcut('Dipirona 500 mg').click()
    await flushPromises()
    await click('prescription-submit')

    expect(q('[data-testid="prescription-error"]')?.textContent).toContain('não tem CRO cadastrado')
    expect(q('[data-testid="prescription-issued"]')).toBeNull()
    expect(w.emitted('issued')).toBeUndefined()
  })

  it('erros por campo da API voltam no item certo', async () => {
    mockApi(async () => {
      throw new ApiError(422, 'validation_error', 'Dados inválidos', { 'items[0].quantity': 'Campo obrigatório do servidor' })
    })
    await mountModal()
    shortcut('Dipirona 500 mg').click()
    await flushPromises()
    await click('prescription-submit')
    expect(document.body.textContent).toContain('Campo obrigatório do servidor')
    expect(q('[data-testid="prescription-error"]')).toBeNull()
  })

  it('403 mostra a falta de permissão', async () => {
    mockApi(async () => {
      throw new ApiError(403, 'forbidden', 'Sem permissão para esta ação')
    })
    await mountModal()
    shortcut('Dipirona 500 mg').click()
    await flushPromises()
    await click('prescription-submit')
    expect(q('[data-testid="prescription-error"]')?.textContent).toContain('Você não tem permissão para emitir receitas.')
  })

  it('o admin carrega os dentistas e precisa escolher um antes de emitir', async () => {
    asRole('admin')
    mockApi()
    await mountModal()
    expect(fetchMock.mock.calls.some(([p]) => p === '/professionals')).toBe(true)
    expect(q('[data-testid="prescription-dentist"]')).not.toBeNull()

    shortcut('Dipirona 500 mg').click()
    await flushPromises()
    await click('prescription-submit')
    expect(issueCall()).toBeUndefined()
    expect(document.body.textContent).toContain('Escolha o dentista emissor')
  })
})

describe('IssueDocumentMenu', () => {
  const mountMenu = async () => {
    const w = await mountSuspended(IssueDocumentMenu, { props: { patientId: 'p1' } })
    mounted.push(w)
    return w
  }

  it.each(['admin', 'dentist'])('%s vê "Emitir documento"', async (role) => {
    asRole(role)
    const w = await mountMenu()
    expect(w.find('[data-testid="issue-document"]').exists()).toBe(true)
    expect(w.text()).toContain('Emitir documento')
  })

  it.each(['reception', null])('%s não vê o menu', async (role) => {
    asRole(role)
    const w = await mountMenu()
    expect(w.find('[data-testid="issue-document"]').exists()).toBe(false)
  })
})
