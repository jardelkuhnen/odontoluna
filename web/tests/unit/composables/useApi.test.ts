import { describe, expect, it, vi } from 'vitest'
import { ApiError, createApiClient, toApiError, type ApiClientDeps } from '~/composables/useApi'

function httpError(status: number, data?: unknown) {
  return Object.assign(new Error(`HTTP ${status}`), { status, data })
}

describe('toApiError', () => {
  it('lê o envelope de erro da API', () => {
    const err = toApiError(httpError(422, {
      error: { code: 'validation_error', message: 'Dados inválidos', fields: { cpf: 'CPF inválido' } }
    }))
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 422, code: 'validation_error', message: 'Dados inválidos' })
    expect(err.fields).toEqual({ cpf: 'CPF inválido' })
  })

  it('envelope sem fields nem message', () => {
    const err = toApiError(httpError(409, { error: { code: 'conflict' } }))
    expect(err).toMatchObject({ status: 409, code: 'conflict', message: '' })
    expect(err.fields).toEqual({})
    expect(err.details).toEqual({ code: 'conflict' })
  })

  it('guarda os campos extras do envelope em details', () => {
    const body = { code: 'schedule_conflict', message: 'Sala ocupada', conflict: { id: 'a1' } }
    expect(toApiError(httpError(409, { error: body })).details).toEqual(body)
  })

  it('usa statusCode quando não há status', () => {
    expect(toApiError({ statusCode: 404 }).status).toBe(404)
  })

  it.each([
    [undefined, 0, 'network_error', 'Sem conexão com o servidor. Verifique a internet e tente de novo.'],
    [new TypeError('fetch failed'), 0, 'network_error', 'Sem conexão com o servidor. Verifique a internet e tente de novo.'],
    [httpError(500), 500, 'server_error', 'Erro no servidor. Tente novamente.'],
    [httpError(502, '<html>'), 502, 'server_error', 'Erro no servidor. Tente novamente.'],
    [httpError(499), 499, 'http_error', 'Não foi possível concluir a ação.'],
    [httpError(413, { error: {} }), 413, 'http_error', 'Não foi possível concluir a ação.']
  ])('sem envelope: %s → %i %s', (input, status, code, message) => {
    expect(toApiError(input)).toMatchObject({ status, code, message })
  })

  it('ApiError passa direto', () => {
    const err = new ApiError(403, 'forbidden', 'Sem permissão')
    expect(toApiError(err)).toBe(err)
    expect(err.name).toBe('ApiError')
  })
})

function setup(overrides: Partial<ApiClientDeps> = {}) {
  let token = 'old'
  const deps = {
    baseURL: 'http://api.test/api/v1',
    fetch: vi.fn(),
    getAccessToken: () => token,
    refresh: vi.fn(async () => {
      token = 'new'
      return true
    }),
    onUnauthorized: vi.fn(async () => {}),
    ...overrides
  }
  return { deps, request: createApiClient(deps as ApiClientDeps) }
}

describe('createApiClient', () => {
  it('envia o token e as opções', async () => {
    const { deps, request } = setup()
    deps.fetch.mockResolvedValueOnce({ data: 1 })
    const signal = new AbortController().signal
    await expect(request('/patients', { method: 'POST', body: { a: 1 }, query: { q: 'ana' }, signal }))
      .resolves.toEqual({ data: 1 })
    expect(deps.fetch).toHaveBeenCalledWith('/patients', {
      baseURL: 'http://api.test/api/v1',
      method: 'POST',
      body: { a: 1 },
      query: { q: 'ana' },
      signal,
      headers: { Authorization: 'Bearer old' },
      timeout: 10_000
    })
  })

  it('sem token não manda Authorization', async () => {
    const { deps, request } = setup({ getAccessToken: () => null })
    deps.fetch.mockResolvedValueOnce({})
    await request('/me')
    expect(deps.fetch.mock.calls[0]![1].headers).toEqual({})
  })

  it('auth: false não manda o token', async () => {
    const { deps, request } = setup()
    deps.fetch.mockResolvedValueOnce({})
    await request('/auth/login', { auth: false })
    expect(deps.fetch.mock.calls[0]![1].headers).toEqual({})
  })

  it('em 401 renova a sessão e repete com o token novo', async () => {
    const { deps, request } = setup()
    deps.fetch.mockRejectedValueOnce(httpError(401)).mockResolvedValueOnce({ data: 'ok' })
    await expect(request('/me')).resolves.toEqual({ data: 'ok' })
    expect(deps.refresh).toHaveBeenCalledOnce()
    expect(deps.fetch).toHaveBeenCalledTimes(2)
    expect(deps.fetch.mock.calls[1]![1].headers).toEqual({ Authorization: 'Bearer new' })
    expect(deps.onUnauthorized).not.toHaveBeenCalled()
  })

  it('refresh falhou: encerra a sessão e lança 401', async () => {
    const { deps, request } = setup({ refresh: vi.fn(async () => false) })
    deps.fetch.mockRejectedValueOnce(httpError(401))
    await expect(request('/me')).rejects.toMatchObject({
      status: 401,
      code: 'unauthorized',
      message: 'Sessão expirada. Entre novamente.'
    })
    expect(deps.onUnauthorized).toHaveBeenCalledOnce()
    expect(deps.fetch).toHaveBeenCalledOnce()
  })

  it('401 de novo depois do refresh: encerra sem novo refresh', async () => {
    const { deps, request } = setup()
    deps.fetch.mockRejectedValue(httpError(401, { error: { code: 'unauthorized', message: 'Não autenticado' } }))
    await expect(request('/me')).rejects.toMatchObject({ status: 401, message: 'Não autenticado' })
    expect(deps.refresh).toHaveBeenCalledOnce()
    expect(deps.onUnauthorized).toHaveBeenCalledOnce()
  })

  it('outro erro depois do refresh só é convertido', async () => {
    const { deps, request } = setup()
    deps.fetch.mockRejectedValueOnce(httpError(401)).mockRejectedValueOnce(httpError(500))
    await expect(request('/me')).rejects.toMatchObject({ status: 500 })
    expect(deps.onUnauthorized).not.toHaveBeenCalled()
  })

  it('401 com auth: false não tenta refresh', async () => {
    const { deps, request } = setup()
    deps.fetch.mockRejectedValueOnce(httpError(401, { error: { code: 'invalid_credentials', message: 'E-mail ou senha inválidos' } }))
    await expect(request('/auth/login', { auth: false }))
      .rejects.toMatchObject({ status: 401, code: 'invalid_credentials' })
    expect(deps.refresh).not.toHaveBeenCalled()
    expect(deps.onUnauthorized).not.toHaveBeenCalled()
  })

  it('outros status não tentam refresh', async () => {
    const { deps, request } = setup()
    deps.fetch.mockRejectedValueOnce(httpError(403))
    await expect(request('/users')).rejects.toBeInstanceOf(ApiError)
    expect(deps.refresh).not.toHaveBeenCalled()
  })

  it('cancelamento repassa o erro original', async () => {
    const { deps, request } = setup()
    const ctrl = new AbortController()
    ctrl.abort()
    const abort = new DOMException('aborted', 'AbortError')
    deps.fetch.mockRejectedValueOnce(abort)
    await expect(request('/patients', { signal: ctrl.signal })).rejects.toBe(abort)
  })
})
