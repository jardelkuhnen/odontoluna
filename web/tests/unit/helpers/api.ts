import { vi } from 'vitest'

/**
 * `useApi` simulado para os testes de unidade dos clientes HTTP. É uma
 * dependência externa (rede), então é o único ponto simulado; em vitest
 * "unit" o Nuxt não injeta o auto-import, por isso entra como global.
 * Chame em `beforeEach` e `vi.unstubAllGlobals()` em `afterEach`.
 */
export function stubUseApi() {
  const api = { get: vi.fn(), post: vi.fn(), put: vi.fn(), patch: vi.fn(), del: vi.fn() }
  vi.stubGlobal('useApi', () => api)
  return api
}
