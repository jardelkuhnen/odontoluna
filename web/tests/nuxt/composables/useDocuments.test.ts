import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport } from '@nuxt/test-utils/runtime'
import { DOCUMENT_PAGE_SIZE, useDocuments } from '~/composables/useDocuments'

type Call = [string, { method?: string, body?: unknown, query?: Record<string, unknown> }]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

beforeEach(() => {
  fetchMock.mockReset()
  fetchMock.mockResolvedValue({ data: {} })
})

const last = () => {
  const [path, o] = fetchMock.mock.calls.at(-1)!
  return { path, method: o.method, body: o.body, query: o.query }
}

describe('useDocuments', () => {
  it('list pede a página do paciente', async () => {
    fetchMock.mockResolvedValue({ data: [{ id: 'd1' }], meta: { total: 1 } })
    expect((await useDocuments().list('p1', 2)).data).toEqual([{ id: 'd1' }])
    expect(last()).toMatchObject({
      path: '/patients/p1/documents', method: 'GET', query: { page: 2, page_size: DOCUMENT_PAGE_SIZE }
    })
  })

  it('downloadUrl devolve só a URL assinada', async () => {
    fetchMock.mockResolvedValue({ data: { url: 'https://s/x', expires_at: 'z' } })
    expect(await useDocuments().downloadUrl('d1')).toBe('https://s/x')
    expect(last()).toMatchObject({
      path: '/documents/d1/download', method: 'GET', query: { disposition: 'attachment' }
    })
  })

  it('downloadUrl pede a URL inline para visualizar', async () => {
    fetchMock.mockResolvedValue({ data: { url: 'https://s/y', expires_at: 'z' } })
    await useDocuments().downloadUrl('d1', 'inline')
    expect(last().query).toEqual({ disposition: 'inline' })
  })

  it('remove chama DELETE', async () => {
    await useDocuments().remove('d1')
    expect(last()).toMatchObject({ path: '/documents/d1', method: 'DELETE' })
  })

  it('upload pede a URL, envia ao storage e confirma', async () => {
    fetchMock
      .mockResolvedValueOnce({ data: { id: 'd1', upload_url: 'https://s/put' } })
      .mockResolvedValueOnce({ data: { id: 'd1', status: 'available' } })
    const puts: { method: string, url: string, headers: Record<string, string> }[] = []
    class FakeXhr {
      upload: { onprogress?: (e: unknown) => void } = {}
      status = 200
      onload?: () => void
      onerror?: () => void
      headers: Record<string, string> = {}
      method = ''
      url = ''
      open(m: string, u: string) {
        this.method = m
        this.url = u
      }

      setRequestHeader(k: string, v: string) { this.headers[k] = v }
      send() {
        puts.push({ method: this.method, url: this.url, headers: this.headers })
        this.upload.onprogress?.({ lengthComputable: true, loaded: 1, total: 2 })
        this.onload?.()
      }
    }
    vi.stubGlobal('XMLHttpRequest', FakeXhr)
    const progress: number[] = []
    const f = new File(['%PDF-1'], 'rg.pdf', { type: 'application/pdf' })

    const doc = await useDocuments().upload('p1', f, 'administrative', p => progress.push(p))

    expect(doc).toMatchObject({ id: 'd1', status: 'available' })
    expect(fetchMock.mock.calls[0]![0]).toBe('/patients/p1/documents')
    expect(fetchMock.mock.calls[0]![1]).toMatchObject({
      method: 'POST',
      body: { category: 'administrative', name: 'rg.pdf', content_type: 'application/pdf', size_bytes: f.size }
    })
    expect(puts).toEqual([{ method: 'PUT', url: 'https://s/put', headers: { 'Content-Type': 'application/pdf' } }])
    expect(progress).toEqual([50])
    expect(fetchMock.mock.calls[1]![0]).toBe('/documents/d1/confirm')
    vi.unstubAllGlobals()
  })

  it('upload recusado pelo storage não confirma', async () => {
    fetchMock.mockResolvedValueOnce({ data: { id: 'd1', upload_url: 'https://s/put' } })
    class FailXhr {
      upload = {}
      status = 403
      onload?: () => void
      onerror?: () => void
      open() {}
      setRequestHeader() {}
      send() { this.onload?.() }
    }
    vi.stubGlobal('XMLHttpRequest', FailXhr)
    const f = new File(['x'], 'a.png', { type: 'image/png' })
    await expect(useDocuments().upload('p1', f, 'clinical', () => {})).rejects.toThrow('storage 403')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    vi.unstubAllGlobals()
  })

  it('upload de tipo não aceito nem chama a API', async () => {
    const f = new File(['x'], 'a.gif', { type: 'image/gif' })
    await expect(useDocuments().upload('p1', f, 'clinical', () => {})).rejects.toThrow()
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
