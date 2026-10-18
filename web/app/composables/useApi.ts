import type { ApiErrorBody } from '~/types/api'

/**
 * Erro da API já convertido: status HTTP (0 sem resposta), `code` e mensagem
 * pt-BR. `details` é o objeto `error` do envelope, com campos extras de
 * alguns erros (ex.: `conflict` no conflito de horário da agenda).
 */
export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
    public readonly fields: Record<string, string> = {},
    public readonly details: Record<string, unknown> = {}
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

/** Converte o erro do $fetch no envelope {"error": {...}} da API (AGENTS.md §8). */
export function toApiError(err: unknown): ApiError {
  if (err instanceof ApiError) return err
  const e = (err ?? {}) as { status?: number, statusCode?: number, data?: unknown }
  const status = e.status ?? e.statusCode ?? 0
  const body = (e.data as Partial<ApiErrorBody> | undefined)?.error
  if (body?.code) return new ApiError(status, body.code, body.message ?? '', body.fields ?? {}, body)
  if (!status) {
    return new ApiError(0, 'network_error', 'Sem conexão com o servidor. Verifique a internet e tente de novo.')
  }
  if (status >= 500) return new ApiError(status, 'server_error', 'Erro no servidor. Tente novamente.')
  return new ApiError(status, 'http_error', 'Não foi possível concluir a ação.')
}

type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

export interface RequestOptions {
  method?: HttpMethod
  body?: object | null
  query?: Record<string, string | number | boolean | null | undefined>
  signal?: AbortSignal
  /** false: sem token e sem refresh (login, refresh, logout). */
  auth?: boolean
}

type Fetch = <T>(path: string, options: {
  baseURL: string
  method?: HttpMethod
  body?: object | null
  query?: RequestOptions['query']
  signal?: AbortSignal
  headers: Record<string, string>
  timeout: number
}) => Promise<T>

export interface ApiClientDeps {
  baseURL: string
  fetch: Fetch
  getAccessToken: () => string | null | undefined
  /** Renova o access token; false quando a sessão acabou. */
  refresh: () => Promise<boolean>
  /** Chamado quando a sessão não pode ser renovada. */
  onUnauthorized: () => Promise<void>
}

/**
 * Cliente HTTP da API: injeta o token, em 401 renova a sessão e repete a
 * requisição uma vez, e converte todo erro em ApiError.
 */
export function createApiClient(deps: ApiClientDeps) {
  function send<T>(path: string, options: RequestOptions): Promise<T> {
    const token = options.auth === false ? null : deps.getAccessToken()
    return deps.fetch<T>(path, {
      baseURL: deps.baseURL,
      method: options.method,
      body: options.body,
      query: options.query,
      signal: options.signal,
      headers: token ? { Authorization: `Bearer ${token}` } : {},
      timeout: 10_000
    })
  }

  return async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
    try {
      return await send<T>(path, options)
    } catch (err) {
      // Cancelamento pedido por quem chamou: repassa sem converter.
      if (options.signal?.aborted) throw err
      const apiErr = toApiError(err)
      if (apiErr.status !== 401 || options.auth === false) throw apiErr
    }

    if (!(await deps.refresh())) {
      await deps.onUnauthorized()
      throw new ApiError(401, 'unauthorized', 'Sessão expirada. Entre novamente.')
    }
    try {
      return await send<T>(path, options)
    } catch (err) {
      const apiErr = toApiError(err)
      if (apiErr.status === 401) await deps.onUnauthorized()
      throw apiErr
    }
  }
}

/** Base da API: no SSR usa o endereço interno, se houver (docker-compose). */
export function useApiBase(): string {
  const config = useRuntimeConfig()
  return (import.meta.server && config.apiBaseServer) || config.public.apiBase
}

/**
 * Único caminho do frontend até a API (AGENTS.md §10). Erros viram ApiError;
 * 403, 5xx e falta de conexão também mostram um aviso.
 */
export function useApi() {
  const auth = useAuth()
  const toast = useToast()
  const request = createApiClient({
    baseURL: useApiBase(),
    fetch: (path, options) => $fetch(path, options),
    getAccessToken: () => auth.accessToken.value,
    refresh: auth.refresh,
    onUnauthorized: auth.logout
  })

  async function api<T>(path: string, options: RequestOptions = {}): Promise<T> {
    try {
      return await request<T>(path, options)
    } catch (err) {
      if (import.meta.client && err instanceof ApiError
        && (err.status === 403 || err.status === 0 || err.status >= 500)) {
        toast.add({ title: 'Erro', description: err.message, color: 'error' })
      }
      throw err
    }
  }

  type Opts = Omit<RequestOptions, 'method' | 'body'>
  return {
    api,
    get: <T>(path: string, options?: Opts) => api<T>(path, { ...options, method: 'GET' }),
    post: <T>(path: string, body?: object | null, options?: Opts) => api<T>(path, { ...options, method: 'POST', body }),
    put: <T>(path: string, body?: object | null, options?: Opts) => api<T>(path, { ...options, method: 'PUT', body }),
    patch: <T>(path: string, body?: object | null, options?: Opts) => api<T>(path, { ...options, method: 'PATCH', body }),
    del: <T>(path: string, options?: Opts) => api<T>(path, { ...options, method: 'DELETE' })
  }
}
