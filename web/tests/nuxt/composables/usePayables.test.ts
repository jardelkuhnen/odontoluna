import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport } from '@nuxt/test-utils/runtime'
import { defaultPayableFilter, PAYABLE_PAGE_SIZE, usePayables } from '~/composables/usePayables'
import type { PayableInput } from '~/types/payables'

type Call = [string, { method?: string, body?: unknown, query?: Record<string, unknown> }]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

beforeEach(() => {
  fetchMock.mockReset()
  fetchMock.mockResolvedValue({ data: {} })
})
afterEach(() => vi.unstubAllGlobals())

const callAt = (i: number) => {
  const [path, o] = fetchMock.mock.calls[i]!
  return { path, method: o.method, body: o.body, query: o.query }
}

const input: PayableInput = {
  description: 'Aluguel', category: 'rent', amount_cents: 520000, due_date: '2026-12-05', recurrence: 'monthly'
}

function stubStorage(status = 200) {
  const puts: { url: string, headers: Record<string, string> }[] = []
  class FakeXhr {
    upload: { onprogress?: (e: unknown) => void } = {}
    status = status
    onload?: () => void
    onerror?: () => void
    url = ''
    headers: Record<string, string> = {}
    open(_: string, u: string) { this.url = u }
    setRequestHeader(k: string, v: string) { this.headers[k] = v }
    send() {
      puts.push({ url: this.url, headers: this.headers })
      this.onload?.()
    }
  }
  vi.stubGlobal('XMLHttpRequest', FakeXhr)
  return puts
}

describe('usePayables', () => {
  it('list pede a página com os filtros e 50 por página', async () => {
    fetchMock.mockResolvedValue({ data: [{ id: 'a' }], meta: { total: 1 } })
    const res = await usePayables().list({ ...defaultPayableFilter(), category: 'lab' }, 2)
    expect(res.data).toEqual([{ id: 'a' }])
    expect(callAt(0)).toMatchObject({
      path: '/payables', method: 'GET',
      query: { status: 'open', due: '30d', category: 'lab', page: 2, page_size: PAYABLE_PAGE_SIZE }
    })
  })

  it('summary usa os mesmos filtros e devolve só o dado', async () => {
    fetchMock.mockResolvedValue({ data: { overdue_count: 1 } })
    expect(await usePayables().summary(defaultPayableFilter())).toEqual({ overdue_count: 1 })
    expect(callAt(0)).toMatchObject({ path: '/payables/summary', method: 'GET', query: { status: 'open', due: '30d' } })
  })

  it('exportCsv pede o CSV do filtro atual', async () => {
    fetchMock.mockResolvedValue('Vencimento;Descrição')
    expect(await usePayables().exportCsv({ ...defaultPayableFilter(), q: 'luz' })).toBe('Vencimento;Descrição')
    expect(callAt(0)).toMatchObject({ path: '/payables/export', method: 'GET', query: { status: 'open', due: '30d', q: 'luz' } })
  })

  it('pay e unpay chamam a ação da conta', async () => {
    fetchMock.mockResolvedValue({ data: { id: 'a', status: 'paid' } })
    expect(await usePayables().pay('a')).toMatchObject({ status: 'paid' })
    expect(callAt(0)).toMatchObject({ path: '/payables/a/pay', method: 'POST' })
    await usePayables().unpay('a')
    expect(callAt(1)).toMatchObject({ path: '/payables/a/unpay', method: 'POST' })
  })

  it('create sem arquivo só cria a conta', async () => {
    fetchMock.mockResolvedValue({ data: { id: 'a' } })
    expect(await usePayables().create(input)).toEqual({ payable: { id: 'a' }, attachmentFailed: false })
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(callAt(0)).toMatchObject({ path: '/payables', method: 'POST', body: input })
  })

  it('create com arquivo cria, pede a URL, envia ao storage e confirma', async () => {
    fetchMock
      .mockResolvedValueOnce({ data: { id: 'a' } })
      .mockResolvedValueOnce({ data: { upload_url: 'https://s/put', expires_at: 'z' } })
      .mockResolvedValueOnce({ data: { id: 'a', attachment: { name: 'boleto.pdf' } } })
    const puts = stubStorage()
    const file = new File(['%PDF-1'], 'boleto.pdf', { type: 'application/pdf' })

    const res = await usePayables().create(input, file)

    expect(res).toEqual({ payable: { id: 'a', attachment: { name: 'boleto.pdf' } }, attachmentFailed: false })
    expect(callAt(1)).toMatchObject({
      path: '/payables/a/attachment', method: 'POST',
      body: { name: 'boleto.pdf', content_type: 'application/pdf', size_bytes: file.size }
    })
    expect(puts).toEqual([{ url: 'https://s/put', headers: { 'Content-Type': 'application/pdf' } }])
    expect(callAt(2)).toMatchObject({ path: '/payables/a/attachment/confirm', method: 'POST' })
  })

  it('anexo recusado pelo storage mantém a conta criada e avisa', async () => {
    fetchMock
      .mockResolvedValueOnce({ data: { id: 'a' } })
      .mockResolvedValueOnce({ data: { upload_url: 'https://s/put', expires_at: 'z' } })
    stubStorage(403)
    const file = new File(['x'], 'nf.png', { type: 'image/png' })

    expect(await usePayables().create(input, file)).toEqual({ payable: { id: 'a' }, attachmentFailed: true })
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('anexo de tipo não aceito não chama a API de anexo', async () => {
    fetchMock.mockResolvedValue({ data: { id: 'a' } })
    const file = new File(['x'], 'a.gif', { type: 'image/gif' })
    expect(await usePayables().create(input, file)).toEqual({ payable: { id: 'a' }, attachmentFailed: true })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('erro ao criar a conta não tenta anexar', async () => {
    fetchMock.mockRejectedValue({ status: 422, data: { error: { code: 'validation_error', message: 'x', fields: { description: 'y' } } } })
    const file = new File(['x'], 'a.pdf', { type: 'application/pdf' })
    await expect(usePayables().create(input, file)).rejects.toMatchObject({ status: 422 })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
})
