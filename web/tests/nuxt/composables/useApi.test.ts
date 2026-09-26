import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport } from '@nuxt/test-utils/runtime'
import { useApi, useApiBase } from '~/composables/useApi'

const { fetchMock, toastAdd } = vi.hoisted(() => ({
  fetchMock: vi.fn(),
  toastAdd: vi.fn()
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('useToast', () => () => ({ add: toastAdd }))

function httpError(status: number) {
  return Object.assign(new Error(`HTTP ${status}`), { status })
}

beforeEach(() => {
  fetchMock.mockReset()
  toastAdd.mockReset()
  useCookie('access_token').value = 'access-1'
})

describe('useApiBase', () => {
  it('no cliente usa a base pública', () => {
    expect(useApiBase()).toBe(useRuntimeConfig().public.apiBase)
  })
})

describe('useApi', () => {
  it.each([
    ['get', 'GET', undefined],
    ['del', 'DELETE', undefined],
    ['post', 'POST', { a: 1 }],
    ['put', 'PUT', { a: 1 }],
    ['patch', 'PATCH', { a: 1 }]
  ] as const)('%s envia %s com token e opções', async (verb, method, body) => {
    fetchMock.mockResolvedValueOnce({ data: 'ok' })
    const api = useApi()
    const query = { page: 2 }
    const result = body
      ? await api[verb as 'post'](`/x`, body, { query })
      : await api[verb as 'get'](`/x`, { query })
    expect(result).toEqual({ data: 'ok' })
    expect(fetchMock).toHaveBeenCalledWith('/x', expect.objectContaining({
      baseURL: useRuntimeConfig().public.apiBase,
      method,
      body,
      query,
      headers: { Authorization: 'Bearer access-1' }
    }))
  })

  it.each([403, 500, 503])('%i mostra aviso e lança', async (status) => {
    fetchMock.mockRejectedValueOnce(httpError(status))
    await expect(useApi().get('/x')).rejects.toMatchObject({ status })
    expect(toastAdd).toHaveBeenCalledOnce()
    expect(toastAdd).toHaveBeenCalledWith(expect.objectContaining({ title: 'Erro', color: 'error' }))
  })

  it('sem conexão mostra aviso', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('fetch failed'))
    await expect(useApi().get('/x')).rejects.toMatchObject({ status: 0 })
    expect(toastAdd).toHaveBeenCalledWith({
      title: 'Erro',
      description: 'Sem conexão com o servidor. Verifique a internet e tente de novo.',
      color: 'error'
    })
  })

  it.each([400, 404, 409, 422, 499])('%i fica com quem chamou, sem aviso', async (status) => {
    fetchMock.mockRejectedValueOnce(httpError(status))
    await expect(useApi().get('/x')).rejects.toMatchObject({ status })
    expect(toastAdd).not.toHaveBeenCalled()
  })

  it('erro que não é da API passa sem aviso', async () => {
    const ctrl = new AbortController()
    ctrl.abort()
    const abort = new DOMException('aborted', 'AbortError')
    fetchMock.mockRejectedValueOnce(abort)
    await expect(useApi().get('/x', { signal: ctrl.signal })).rejects.toBe(abort)
    expect(toastAdd).not.toHaveBeenCalled()
  })
})
