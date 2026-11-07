import { beforeEach, describe, expect, it, vi } from 'vitest'
import { clearNuxtData } from '#app'
import { mockNuxtImport, mountSuspended } from '@nuxt/test-utils/runtime'
import AttendancePage from '~/pages/settings/attendance.vue'

type Call = [string, { method?: string, body?: { change_notice_minutes?: number, provider?: string, model?: string } }]
const { fetchMock } = vi.hoisted(() => ({ fetchMock: vi.fn<(...args: Call) => Promise<unknown>>() }))
mockNuxtImport('$fetch', () => fetchMock)

// Simula o servidor: sem chave de Claude, com chave de Gemini, canal sempre desligado.
function integrationOf(provider?: string) {
  const state = provider === 'gemini' ? 'credentials_present' : provider === 'claude' ? 'missing_credentials' : 'simulator'
  return { state, channel_active: false }
}

function ok() {
  fetchMock.mockImplementation(async (path, opts) => {
    if (path === '/clinic/self-service') {
      if (opts.method === 'PUT') return { data: opts.body }
      return { data: { change_notice_minutes: 90 } }
    }
    if (path === '/clinic/assistant') {
      if (opts.method === 'PUT') return { data: { ...opts.body, integration: integrationOf(opts.body?.provider) } }
      return { data: { provider: 'simulator', model: '', integration: integrationOf('simulator') } }
    }
    throw new Error(`caminho inesperado ${path}`)
  })
}

// O USelect é de Reka UI e difícil de abrir no jsdom: emite a escolha direto.
async function selectProvider(w: Awaited<ReturnType<typeof mountSuspended>>, provider: string, model: string) {
  w.findComponent({ name: 'USelect' }).vm.$emit('update:modelValue', provider)
  await nextTick()
  await w.get('[data-testid="attendance-model"]').setValue(model)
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
    expect(w.text()).toContain('não chama Claude, Gemini nem outro modelo e não ativa o WhatsApp')
    expect(w.get('[data-testid="attendance-hours"]').element).toHaveProperty('value', '1')
    expect(w.get('[data-testid="attendance-minutes"]').element).toHaveProperty('value', '30')
    expect(w.get('[data-testid="attendance-summary"]').text()).toMatch(/1 hora e 30 minutos/)
    expect(w.text()).not.toMatch(/api_key|chave de API salva/i)
  })

  it('mostra o estado salvo da integração: simulação, sem chave e canal desligado', async () => {
    ok()
    const w = await mountSuspended(AttendancePage)
    const status = w.get('[data-testid="attendance-integration"]').text()
    expect(status).toContain('Estado salvo: Simulação')
    expect(status).toContain('sem chamada externa')
    expect(status).toContain('O canal de WhatsApp não está ativo')
  })

  it('depois de salvar, o estado vem do servidor e não do formulário', async () => {
    ok()
    const w = await mountSuspended(AttendancePage)
    // Claude sem chave no servidor.
    await selectProvider(w, 'claude', 'claude-sonnet-4-5')
    expect(w.get('[data-testid="attendance-integration"]').text()).toContain('Simulação')
    await w.get('form').trigger('submit')
    await vi.waitFor(() => expect(w.get('[data-testid="attendance-integration"]').text()).toContain('Claude escolhido, sem chave no servidor'))
    expect(w.get('[data-testid="attendance-integration"]').text()).toContain('encaminha a conversa à recepção')

    // Gemini com chave no servidor, mas canal não ativado.
    await selectProvider(w, 'gemini', 'gemini-2.5-flash')
    await w.get('form').trigger('submit')
    await vi.waitFor(() => expect(w.get('[data-testid="attendance-integration"]').text()).toContain('Gemini escolhido, canal não ativado'))
    expect(w.get('[data-testid="attendance-integration"]').text()).toContain('nenhuma chamada paga é feita')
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
