import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport } from '@nuxt/test-utils/runtime'
import { useSignup, type SignupForm } from '~/composables/useSignup'

type Call = [string, { method?: string, body?: Record<string, unknown>, headers: Record<string, string> }]
const { fetchMock } = vi.hoisted(() => ({
  fetchMock: vi.fn<(...args: Call) => Promise<unknown>>()
}))
mockNuxtImport('$fetch', () => fetchMock)

const form: SignupForm = {
  tradeName: ' Clínica Sorriso ',
  documentType: 'cnpj',
  document: '11.222.333/0001-81',
  name: 'Ana Souza',
  email: ' ana@clinica.com.br ',
  password: 'segredo123',
  passwordConfirm: 'segredo123'
}

beforeEach(() => {
  fetchMock.mockReset()
  // Token antigo no navegador não vai para as rotas públicas.
  useCookie('access_token').value = 'access-velho'
})

const sent = () => fetchMock.mock.calls.map(([path, o]) => ({ path, method: o.method, body: o.body, headers: o.headers }))

describe('useSignup', () => {
  it('signup envia o corpo da API e devolve data', async () => {
    const result = { clinic: { id: 'c1', trade_name: 'Clínica Sorriso' }, admin: { id: 'u1', name: 'Ana Souza', email: 'ana@clinica.com.br' } }
    fetchMock.mockResolvedValueOnce({ data: result })

    await expect(useSignup().signup(form)).resolves.toEqual(result)
    expect(sent()).toEqual([{
      path: '/auth/signup',
      method: 'POST',
      body: {
        clinic: { trade_name: 'Clínica Sorriso', document_type: 'cnpj', document: '11.222.333/0001-81' },
        admin: { name: 'Ana Souza', email: 'ana@clinica.com.br', password: 'segredo123' }
      },
      headers: {}
    }])
  })

  it.each([
    ['verifyEmail', (s: ReturnType<typeof useSignup>) => s.verifyEmail('tok'), '/auth/verify-email', { token: 'tok' }],
    ['resendVerification', (s: ReturnType<typeof useSignup>) => s.resendVerification(' ana@clinica.com.br '), '/auth/resend-verification', { email: 'ana@clinica.com.br' }],
    ['forgotPassword', (s: ReturnType<typeof useSignup>) => s.forgotPassword(' ana@clinica.com.br '), '/auth/forgot-password', { email: 'ana@clinica.com.br' }],
    ['resetPassword', (s: ReturnType<typeof useSignup>) => s.resetPassword('tok', 'segredo123'), '/auth/reset-password', { token: 'tok', password: 'segredo123' }]
  ])('%s', async (_name, call, path, body) => {
    fetchMock.mockResolvedValueOnce(undefined)
    await call(useSignup())
    expect(sent()).toEqual([{ path, method: 'POST', body, headers: {} }])
  })

  it('401 não tenta renovar a sessão', async () => {
    fetchMock.mockRejectedValueOnce(Object.assign(new Error('HTTP 401'), { status: 401, data: { error: { code: 'unauthorized', message: 'x' } } }))
    await expect(useSignup().verifyEmail('tok')).rejects.toMatchObject({ status: 401 })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
})
