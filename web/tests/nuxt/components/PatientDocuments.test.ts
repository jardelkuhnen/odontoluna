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
})
