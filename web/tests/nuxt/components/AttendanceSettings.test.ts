import { beforeEach, describe, expect, it, vi } from 'vitest'
import { clearNuxtData } from '#app'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import AttendancePage from '~/pages/settings/attendance.vue'

type Call = [string, { method?: string, body?: { change_notice_minutes?: number, provider?: string, model?: string } }]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

function ok() {
  fetchMock.mockImplementation(async (path, opts) => {
    if (path === '/clinic/self-service') {
      if (opts.method === 'PUT') return { data: opts.body }
      return { data: { change_notice_minutes: 90 } }
    }
    if (path === '/clinic/assistant') {
      if (opts.method === 'PUT') return { data: opts.body }
      return { data: { provider: 'simulator', model: '' } }
    }
    throw new Error(`caminho inesperado ${path}`)
  })
}

beforeEach(async () => {
  fetchMock.mockReset()
  await clearNuxtData('settings:attendance')
})

describe('Atendimento automático', () => {
  it('mostra o prazo em horas e minutos e avisa que o atendimento está desligado', async () => {
    ok()
    const w = await mountSuspended(AttendancePage)
    expect(w.text()).toContain('Atendimento ainda desligado')
    expect(w.text()).toContain('não chama Claude, Gemini nem outro modelo')
    expect(w.get('[data-testid="attendance-hours"]').element).toHaveProperty('value', '1')
    expect(w.get('[data-testid="attendance-minutes"]').element).toHaveProperty('value', '30')
    expect(w.get('[data-testid="attendance-summary"]').text()).toMatch(/1 hora e 30 minutos/)
    expect(w.text()).not.toMatch(/api_key|chave de API salva/i)
  })

  it('salva o prazo em minutos e a simulação sem modelo', async () => {
    ok()
    const w = await mountSuspended(AttendancePage)
    await w.get('form').trigger('submit')
    await vi.waitFor(() => expect(w.get('[data-testid="attendance-saved"]').text()).toMatch(/salvas nesta clínica/i))
    const puts = fetchMock.mock.calls.filter(([, opts]) => opts.method === 'PUT')
    expect(puts.map(([path, opts]) => ({ path, body: opts.body }))).toEqual([
      { path: '/clinic/self-service', body: { change_notice_minutes: 90 } },
      { path: '/clinic/assistant', body: { provider: 'simulator', model: '' } }
    ])
  })

  it('mostra erro quando o carregamento falha', async () => {
    fetchMock.mockRejectedValue(Object.assign(new Error('falha'), {
      status: 500,
      data: { error: { code: 'internal_error', message: 'Erro interno. Tente novamente.' } }
    }))
    const w = await mountSuspended(AttendancePage)
    expect(w.get('[data-testid="attendance-load-error"]').text()).toMatch(/Não foi possível carregar/)
    expect(w.find('form').exists()).toBe(false)
  })
})
