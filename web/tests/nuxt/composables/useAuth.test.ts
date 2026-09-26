import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport } from '@nuxt/test-utils/runtime'
import { useAuth } from '~/composables/useAuth'
import type { Clinic, Session, User } from '~/types/api'

type Call = [string, { method?: string, body?: Record<string, unknown>, headers: Record<string, string> }]
const { fetchMock, push } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>(),
  push: vi.fn()
}))
mockNuxtImport('$fetch', () => fetchMock)
mockNuxtImport('useCookie', original => vi.fn(original))
mockNuxtImport('useRouter', original => () => ({ ...original(), push }))

const admin: User = { id: 'u1', name: 'Ana Souza', email: 'admin@demo.odontoluna.dev', role: 'admin', cro: null }
const clinic: Clinic = { id: 'c1', trade_name: 'Clínica Demo' }

function session(n: number): Session {
  return { access_token: `access-${n}`, refresh_token: `refresh-${n}`, expires_in: 900, user: admin }
}

function httpError(status: number, data?: unknown) {
  return Object.assign(new Error(`HTTP ${status}`), { status, data })
}

const calls = () => fetchMock.mock.calls.map(([path, o]) => `${o.method ?? 'GET'} ${path}`)

function setCookie(name: string, value: string) {
  document.cookie = `${name}=${value}; path=/`
}

beforeEach(() => {
  fetchMock.mockReset()
  push.mockReset()
  const auth = useAuth()
  clearNuxtState(['auth:user', 'auth:clinic'])
  // Zera os cookies pelo próprio useCookie, que é quem os lê.
  useCookie('access_token').value = null
  useCookie('refresh_token').value = null
  expect(auth.isAuthenticated.value).toBe(false)
})

describe('useAuth', () => {
  it('login guarda tokens, usuário e clínica', async () => {
    fetchMock
      .mockResolvedValueOnce({ data: session(1) })
      .mockResolvedValueOnce({ data: { user: admin, clinic } })
    const auth = useAuth()
    await auth.login('admin@demo.odontoluna.dev', 'demo1234')

    expect(fetchMock.mock.calls[0]).toEqual(['/auth/login', expect.objectContaining({
      method: 'POST',
      body: { email: 'admin@demo.odontoluna.dev', password: 'demo1234' },
      headers: {}
    })])
    expect(fetchMock.mock.calls[1]![1].headers).toEqual({ Authorization: 'Bearer access-1' })
    expect(auth.isAuthenticated.value).toBe(true)
    expect(auth.user.value).toEqual(admin)
    expect(auth.clinic.value).toEqual(clinic)
    expect(auth.accessToken.value).toBe('access-1')
    expect(useCookie('refresh_token').value).toBe('refresh-1')
  })

  it('login com credenciais erradas lança o erro da API e não abre sessão', async () => {
    fetchMock.mockRejectedValueOnce(httpError(401, {
      error: { code: 'invalid_credentials', message: 'E-mail ou senha inválidos' }
    }))
    const auth = useAuth()
    await expect(auth.login('a@b.co', 'x')).rejects.toMatchObject({ code: 'invalid_credentials' })
    expect(auth.isAuthenticated.value).toBe(false)
    expect(calls()).toEqual(['POST /auth/login'])
  })

  it('hasRole confere o papel do usuário', async () => {
    const auth = useAuth()
    expect(auth.hasRole('admin')).toBe(false)
    fetchMock.mockResolvedValueOnce({ data: session(1) }).mockResolvedValueOnce({ data: { user: admin, clinic } })
    await auth.login('a@b.co', 'x')
    expect(auth.hasRole('admin')).toBe(true)
    expect(auth.hasRole('dentist', 'admin')).toBe(true)
    expect(auth.hasRole('dentist', 'reception')).toBe(false)
    expect(auth.hasRole()).toBe(false)
  })

  it('começa sem sessão', () => {
    const auth = useAuth()
    expect(auth.user.value).toBeNull()
    expect(auth.clinic.value).toBeNull()
  })

  it('guarda os tokens em cookie por 7 dias, SameSite=Lax', () => {
    vi.mocked(useCookie).mockClear()
    useAuth()
    // Fora do `nuxt dev` (os testes rodam como produção) o cookie exige HTTPS.
    const options = { maxAge: 604_800, sameSite: 'lax', secure: true }
    expect(useCookie).toHaveBeenCalledWith('access_token', options)
    expect(useCookie).toHaveBeenCalledWith('refresh_token', options)
  })

  describe('refresh', () => {
    it('sem refresh token não chama a API', async () => {
      await expect(useAuth().refresh()).resolves.toBe(false)
      expect(fetchMock).not.toHaveBeenCalled()
    })

    it('troca os dois tokens', async () => {
      setCookie('refresh_token', 'refresh-1')
      fetchMock.mockResolvedValueOnce({ data: session(2) })
      const auth = useAuth()
      await expect(auth.refresh()).resolves.toBe(true)
      expect(fetchMock).toHaveBeenCalledWith('/auth/refresh', expect.objectContaining({
        method: 'POST',
        body: { refresh_token: 'refresh-1' },
        headers: {}
      }))
      expect(auth.accessToken.value).toBe('access-2')
      expect(useCookie('refresh_token').value).toBe('refresh-2')
      expect(auth.user.value).toEqual(admin)
    })

    it('chamadas simultâneas fazem um refresh só', async () => {
      setCookie('refresh_token', 'refresh-1')
      let resolve!: (v: unknown) => void
      fetchMock.mockReturnValueOnce(new Promise((r) => {
        resolve = r
      }))
      const auth = useAuth()
      const all = Promise.all([auth.refresh(), auth.refresh(), useAuth().refresh()])
      resolve({ data: session(2) })
      await expect(all).resolves.toEqual([true, true, true])
      expect(calls()).toEqual(['POST /auth/refresh'])

      // Terminado, o próximo refresh chama a API de novo.
      fetchMock.mockResolvedValueOnce({ data: session(3) })
      await auth.refresh()
      expect(calls()).toEqual(['POST /auth/refresh', 'POST /auth/refresh'])
    })

    it('falhou: limpa a sessão', async () => {
      setCookie('access_token', 'access-1')
      setCookie('refresh_token', 'refresh-1')
      fetchMock.mockRejectedValueOnce(httpError(401))
      const auth = useAuth()
      await expect(auth.refresh()).resolves.toBe(false)
      expect(auth.accessToken.value).toBeNull()
      expect(useCookie('refresh_token').value).toBeFalsy()
    })
  })

  describe('init', () => {
    it('sem tokens não chama a API', async () => {
      await useAuth().init()
      expect(fetchMock).not.toHaveBeenCalled()
    })

    it('com token carrega usuário e clínica', async () => {
      setCookie('access_token', 'access-1')
      fetchMock.mockResolvedValueOnce({ data: { user: admin, clinic } })
      const auth = useAuth()
      await auth.init()
      expect(calls()).toEqual(['GET /me'])
      expect(auth.clinic.value).toEqual(clinic)

      // Já carregado: não busca de novo.
      await auth.init()
      expect(calls()).toEqual(['GET /me'])
    })

    it('só com refresh token renova e carrega', async () => {
      setCookie('refresh_token', 'refresh-1')
      fetchMock
        .mockRejectedValueOnce(httpError(401))
        .mockResolvedValueOnce({ data: session(2) })
        .mockResolvedValueOnce({ data: { user: admin, clinic } })
      const auth = useAuth()
      await auth.init()
      expect(calls()).toEqual(['GET /me', 'POST /auth/refresh', 'GET /me'])
      expect(fetchMock.mock.calls[2]![1].headers).toEqual({ Authorization: 'Bearer access-2' })
      expect(auth.isAuthenticated.value).toBe(true)
    })

    it('token recusado mesmo depois do refresh: limpa a sessão', async () => {
      setCookie('access_token', 'access-1')
      setCookie('refresh_token', 'refresh-1')
      fetchMock
        .mockRejectedValueOnce(httpError(401))
        .mockResolvedValueOnce({ data: session(2) })
        .mockRejectedValueOnce(httpError(401))
      const auth = useAuth()
      await expect(auth.init()).resolves.toBeUndefined()
      expect(calls()).toEqual(['GET /me', 'POST /auth/refresh', 'GET /me'])
      expect(auth.isAuthenticated.value).toBe(false)
      expect(auth.accessToken.value).toBeNull()
      expect(useCookie('refresh_token').value).toBeFalsy()
    })

    it('sessão vencida: limpa sem lançar', async () => {
      setCookie('access_token', 'access-1')
      setCookie('refresh_token', 'refresh-1')
      fetchMock.mockRejectedValueOnce(httpError(401)).mockRejectedValueOnce(httpError(401))
      const auth = useAuth()
      await expect(auth.init()).resolves.toBeUndefined()
      expect(auth.isAuthenticated.value).toBe(false)
      expect(auth.accessToken.value).toBeNull()
    })

    it('API fora do ar: fica sem usuário, mas mantém os tokens', async () => {
      setCookie('access_token', 'access-1')
      fetchMock.mockRejectedValueOnce(new TypeError('fetch failed'))
      const auth = useAuth()
      await expect(auth.init()).resolves.toBeUndefined()
      expect(auth.isAuthenticated.value).toBe(false)
      expect(auth.accessToken.value).toBe('access-1')
    })
  })

  describe('logout', () => {
    it('revoga o refresh token, limpa e vai para o login', async () => {
      fetchMock.mockResolvedValueOnce({ data: session(1) }).mockResolvedValueOnce({ data: { user: admin, clinic } })
      const auth = useAuth()
      await auth.login('a@b.co', 'x')
      fetchMock.mockResolvedValueOnce(undefined)
      await auth.logout()
      expect(fetchMock).toHaveBeenLastCalledWith('/auth/logout', expect.objectContaining({
        method: 'POST',
        body: { refresh_token: 'refresh-1' },
        headers: {}
      }))
      expect(auth.isAuthenticated.value).toBe(false)
      expect(auth.clinic.value).toBeNull()
      expect(auth.accessToken.value).toBeNull()
      expect(push).toHaveBeenCalledWith('/login')
    })

    it('falha na API não impede o logout', async () => {
      setCookie('refresh_token', 'refresh-1')
      fetchMock.mockRejectedValueOnce(new TypeError('fetch failed'))
      const auth = useAuth()
      await expect(auth.logout()).resolves.toBeUndefined()
      expect(useCookie('refresh_token').value).toBeFalsy()
      expect(push).toHaveBeenCalledWith('/login')
    })

    it('sem sessão só redireciona', async () => {
      await useAuth().logout()
      expect(fetchMock).not.toHaveBeenCalled()
      expect(push).toHaveBeenCalledWith('/login')
    })
  })
})
