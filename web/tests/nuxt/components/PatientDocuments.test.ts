import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import { flushPromises } from '@vue/test-utils'
import PatientDocuments from '~/components/documents/PatientDocuments.vue'
import { ApiError } from '~/composables/useApi'

type Call = [string, { query?: Record<string, unknown> }]
const { fetchMock, toastAdd } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(),
  toastAdd: vi.fn()
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))

const doc = {
  id: 'd1', patient_id: 'p1', category: 'administrative', name: 'RG da Maria.pdf',
  content_type: 'application/pdf', size_bytes: 2048, status: 'available',
  uploaded_by: 'u1', uploaded_by_name: 'Dra. Ana Souza', created_at: '2026-11-01T12:00:00Z'
}

const tab = { opener: 'x' as unknown, location: { href: '' }, close: vi.fn() }
const storageFetch = vi.fn()

function mockApi(download: () => Promise<unknown>) {
  fetchMock.mockImplementation(async (path) => {
    if (path === '/patients/p1/documents') return { data: [doc], meta: { page: 1, page_size: 20, total: 1 } }
    return await download()
  })
}
const signed = (url: string) => async () => ({ data: { url, expires_at: 'z' } })

const mount = () => mountSuspended(PatientDocuments, { props: { patientId: 'p1' } })

beforeEach(() => {
  fetchMock.mockReset()
  toastAdd.mockReset()
  tab.opener = 'x'
  tab.location.href = ''
  tab.close.mockReset()
  storageFetch.mockReset()
  vi.stubGlobal('open', vi.fn(() => tab))
  vi.stubGlobal('fetch', storageFetch)
  URL.createObjectURL = vi.fn(() => 'blob:abc')
  URL.revokeObjectURL = vi.fn()
})
afterEach(() => {
  vi.unstubAllGlobals()
})

const downloadCall = () => fetchMock.mock.calls.find(([p]) => p === '/documents/d1/download')!

describe('PatientDocuments', () => {
  it('mostra o nome de quem enviou ao lado da data', async () => {
    mockApi(signed('https://s/x'))
    const w = await mount()
    await flushPromises()
    expect(w.get('[data-testid="document-list"]').text()).toContain('enviado por Dra. Ana Souza em')
  })

  it('Visualizar abre a aba antes do await e navega para a URL inline', async () => {
    let resolve!: (v: unknown) => void
    mockApi(() => new Promise((r) => {
      resolve = r
    }))
    const w = await mount()
    await flushPromises()

    await w.get('[aria-label="Visualizar"]').trigger('click')
    expect(window.open).toHaveBeenCalledWith('', '_blank')
    expect(tab.location.href).toBe('')

    resolve({ data: { url: 'https://s/inline', expires_at: 'z' } })
    await flushPromises()
    expect(downloadCall()[1].query).toEqual({ disposition: 'inline' })
    expect(tab.location.href).toBe('https://s/inline')
    expect(tab.opener).toBeNull()
  })

  it('Visualizar fecha a aba e avisa quando a API falha', async () => {
    mockApi(async () => {
      throw new ApiError(403, 'forbidden', 'Sem acesso')
    })
    const w = await mount()
    await flushPromises()

    await w.get('[aria-label="Visualizar"]').trigger('click')
    await flushPromises()
    expect(tab.close).toHaveBeenCalled()
    expect(toastAdd).toHaveBeenCalledWith(expect.objectContaining({ color: 'error' }))
  })

  it('Baixar busca o arquivo e dispara o download do blob com o nome original', async () => {
    mockApi(signed('https://s/attach'))
    storageFetch.mockResolvedValue({ ok: true, blob: async () => new Blob(['pdf']) })
    const clicks: { href: string, download: string }[] = []
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicks.push({ href: this.href, download: this.download })
    })
    const w = await mount()
    await flushPromises()

    await w.get('[aria-label="Baixar"]').trigger('click')
    await flushPromises()
    expect(downloadCall()[1].query).toEqual({ disposition: 'attachment' })
    expect(storageFetch).toHaveBeenCalledWith('https://s/attach')
    expect(clicks).toEqual([{ href: 'blob:abc', download: 'RG da Maria.pdf' }])
    expect(toastAdd).not.toHaveBeenCalled()
  })

  it.each([
    ['o storage responde erro', () => storageFetch.mockResolvedValue({ ok: false, status: 403 })],
    ['a rede falha', () => storageFetch.mockRejectedValue(new TypeError('Load failed'))]
  ])('Baixar avisa com toast quando %s', async (_, arrange) => {
    mockApi(signed('https://s/attach'))
    arrange()
    const w = await mount()
    await flushPromises()

    await w.get('[aria-label="Baixar"]').trigger('click')
    await flushPromises()
    expect(toastAdd).toHaveBeenCalledWith(expect.objectContaining({
      description: 'Não foi possível baixar o documento. Tente novamente.', color: 'error'
    }))
  })

  it('Baixar avisa com toast quando a API devolve 5xx', async () => {
    mockApi(async () => {
      throw new ApiError(500, 'internal', 'boom')
    })
    const w = await mount()
    await flushPromises()

    await w.get('[aria-label="Baixar"]').trigger('click')
    await flushPromises()
    expect(toastAdd).toHaveBeenCalledWith(expect.objectContaining({
      description: 'Não foi possível baixar o documento. Tente novamente.'
    }))
  })

  describe('termo de atendimento', () => {
    const term = {
      ...doc, id: 't1', category: 'visit_term', name: 'Termo de atendimento 01/11/2026 14:05',
      appointment_id: 'a1', appointment_starts_at: '2026-11-01T17:00:00Z', content_sha256: 'f'.repeat(64),
      reopened_at: null, uploaded_by_name: 'Rita'
    }
    // Um paciente por teste: o useAsyncData guarda a lista pela chave da ficha.
    let seq = 0
    const mountWith = async (docs: unknown[]) => {
      useState('auth:user').value = { id: 'u1', role: 'admin' }
      fetchMock.mockImplementation(async () => ({ data: docs, meta: { page: 1, page_size: 20, total: docs.length } }))
      const w = await mountSuspended(PatientDocuments, { props: { patientId: `termo-${seq++}` } })
      await flushPromises()
      return w
    }

    it('mostra a categoria, o vínculo com a consulta e quem coletou', async () => {
      const w = await mountWith([term])
      const row = w.get('[data-testid="document-list"]').text()
      expect(row).toContain('Termo de atendimento 01/11/2026 14:05')
      expect(row).toContain('coletado por Rita')
      expect(w.get('[data-testid="document-appointment"]').text()).toContain('Consulta de 01/11/2026 14:00')
      expect(w.find('[data-testid="document-reopened"]').exists()).toBe(false)
    })

    it('termo de consulta reaberta ganha o selo Consulta reaberta', async () => {
      const w = await mountWith([{ ...term, reopened_at: '2026-11-02T12:00:00Z' }])
      expect(w.get('[data-testid="document-reopened"]').text()).toBe('Consulta reaberta')
    })

    it('o termo não tem botão de excluir; os demais documentos têm (admin)', async () => {
      const w = await mountWith([term, doc])
      expect(w.findAll('[aria-label="Excluir"]')).toHaveLength(1)
    })

    it('o filtro por categoria pede só aquela categoria à API, a partir da página 1', async () => {
      const w = await mountWith([term])
      expect(fetchMock.mock.calls.at(-1)![1].query).toEqual({ page: 1, page_size: 20 })

      const options = w.get('[data-testid="document-filter"]').findAll('button')
      const termOption = options.find(b => b.text() === 'Termo de atendimento')!
      await termOption.trigger('click')
      await flushPromises()
      expect(fetchMock.mock.calls.at(-1)![1].query).toEqual({ page: 1, page_size: 20, category: 'visit_term' })

      await options.find(b => b.text() === 'Todos')!.trigger('click')
      await flushPromises()
      expect(fetchMock.mock.calls.at(-1)![1].query).toEqual({ page: 1, page_size: 20 })
    })

    it('o seletor de envio não oferece o termo', async () => {
      const w = await mountWith([])
      const upload = w.get('[data-testid="document-upload"]').text()
      expect(upload).not.toContain('Termo de atendimento')
    })
  })

  describe('documento emitido (receita)', () => {
    const issued = {
      ...doc, id: 'i1', category: 'issued', name: 'Receituário simples 29/11/2026 14:05', uploaded_by_name: 'Dra. Mariana'
    }
    let seq = 0
    const mountAs = async (role: string, docs: unknown[]) => {
      useState('auth:user').value = { id: 'u1', role }
      fetchMock.mockImplementation(async () => ({ data: docs, meta: { page: 1, page_size: 20, total: docs.length } }))
      const w = await mountSuspended(PatientDocuments, { props: { patientId: `emitido-${seq++}` } })
      await flushPromises()
      return w
    }

    it('mostra o selo Emitido e quem emitiu; não tem botão de excluir', async () => {
      const w = await mountAs('admin', [issued])
      const row = w.get('[data-testid="document-list"]').text()
      expect(row).toContain('Receituário simples 29/11/2026 14:05')
      expect(row).toContain('emitido por Dra. Mariana')
      expect(row).toContain('Emitido')
      expect(w.findAll('[aria-label="Excluir"]')).toHaveLength(0)
    })

    it.each(['admin', 'dentist'])('%s tem o menu "Emitir documento" e o filtro Emitido', async (role) => {
      const w = await mountAs(role, [])
      expect(w.find('[data-testid="issue-document"]').exists()).toBe(true)
      expect(w.get('[data-testid="document-filter"]').text()).toContain('Emitido')
    })

    it('a recepção não tem o menu nem o filtro Emitido', async () => {
      const w = await mountAs('reception', [])
      expect(w.find('[data-testid="issue-document"]').exists()).toBe(false)
      expect(w.get('[data-testid="document-filter"]').text()).not.toContain('Emitido')
    })
  })
})
