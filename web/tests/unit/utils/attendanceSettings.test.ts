import { describe, expect, it } from 'vitest'
import type { AssistantSettings } from '~/types/api'
import {
  ASSISTANT_SETTINGS_PATH,
  DEFAULT_CHANGE_NOTICE_MINUTES,
  MAX_CHANGE_NOTICE_MINUTES,
  SELF_SERVICE_PATH,
  assistantFormErrors,
  assistantPayload,
  integrationStatus,
  selectedProvider,
  noticeFormErrors,
  noticeMinutes,
  noticePayload,
  noticeSummary,
  parseWhole,
  splitNotice,
  toAttendanceForm
} from '~/utils/attendanceSettings'

describe('parseWhole', () => {
  it.each([
    ['0', 0],
    ['15', 15],
    [' 168 ', 168],
    ['0002', 2]
  ])('aceita %s', (raw, expected) => {
    expect(parseWhole(raw)).toBe(expected)
  })

  it.each(['', '  ', '-1', '1.5', '1e2', '1,5', '08:00', '999999', '1 2'])('rejeita %s', (raw) => {
    expect(parseWhole(raw)).toBeNull()
  })
})

describe('splitNotice', () => {
  it('separa horas e minutos', () => {
    expect(splitNotice(0)).toEqual({ hours: '0', minutes: '0' })
    expect(splitNotice(45)).toEqual({ hours: '0', minutes: '45' })
    expect(splitNotice(120)).toEqual({ hours: '2', minutes: '0' })
    expect(splitNotice(90)).toEqual({ hours: '1', minutes: '30' })
    expect(splitNotice(MAX_CHANGE_NOTICE_MINUTES)).toEqual({ hours: '168', minutes: '0' })
  })

  it('fora da faixa volta às 2 horas', () => {
    expect(splitNotice(-1)).toEqual({ hours: '2', minutes: '0' })
    expect(splitNotice(MAX_CHANGE_NOTICE_MINUTES + 1)).toEqual({ hours: '2', minutes: '0' })
    expect(splitNotice(1.5)).toEqual({ hours: '2', minutes: '0' })
    expect(splitNotice(Number.NaN)).toEqual({ hours: '2', minutes: '0' })
  })
})

describe('noticeFormErrors e noticeMinutes', () => {
  it('soma horas e minutos', () => {
    expect(noticeFormErrors('2', '0')).toEqual({})
    expect(noticeMinutes('2', '15')).toBe(135)
    expect(noticeMinutes(' 0 ', ' 0 ')).toBe(0)
    expect(noticeMinutes('168', '0')).toBe(MAX_CHANGE_NOTICE_MINUTES)
    expect(noticeMinutes('0', '59')).toBe(59)
  })

  it('rejeita parte inválida e o total acima de 7 dias', () => {
    expect(noticeFormErrors('', '0').hours).toBeTruthy()
    expect(noticeFormErrors('169', '0').hours).toBeTruthy()
    expect(noticeFormErrors('1', '60').minutes).toBeTruthy()
    expect(noticeFormErrors('1.5', '0').hours).toBeTruthy()
    expect(noticeFormErrors('-1', '0').hours).toBeTruthy()
    expect(noticeFormErrors('168', '1').minutes).toMatch(/7 dias/)
    expect(noticeMinutes('168', '1')).toBeNull()
    expect(noticeMinutes('x', 'y')).toBeNull()
  })
})

describe('noticeSummary', () => {
  it('explica zero, unidades e o máximo', () => {
    expect(noticeSummary(0)).toMatch(/Sem antecedência mínima/)
    expect(noticeSummary(1)).toMatch(/até 1 minuto antes/)
    expect(noticeSummary(2)).toMatch(/até 2 minutos antes/)
    expect(noticeSummary(60)).toMatch(/até 1 hora antes/)
    expect(noticeSummary(120)).toMatch(/até 2 horas antes/)
    expect(noticeSummary(61)).toMatch(/até 1 hora e 1 minuto antes/)
    expect(noticeSummary(90)).toMatch(/até 1 hora e 30 minutos antes/)
    expect(noticeSummary(1440)).toMatch(/até 1 dia antes/)
    expect(noticeSummary(1441)).toMatch(/até 1 dia e 1 minuto antes/)
    expect(noticeSummary(1500)).toMatch(/até 1 dia e 1 hora antes/)
    expect(noticeSummary(2880)).toMatch(/até 2 dias antes/)
    expect(noticeSummary(10079)).toBe(
      'O paciente pode cancelar ou remarcar até 6 dias, 23 horas e 59 minutos antes do início da consulta.'
    )
    expect(noticeSummary(MAX_CHANGE_NOTICE_MINUTES)).toMatch(/até 7 dias antes/)
  })

  it('recusa valor fora da faixa', () => {
    expect(noticeSummary(-1)).toMatch(/0 minutos e 7 dias/)
    expect(noticeSummary(MAX_CHANGE_NOTICE_MINUTES + 1)).toMatch(/0 minutos e 7 dias/)
    expect(noticeSummary(1.2)).toMatch(/0 minutos e 7 dias/)
  })
})

describe('noticePayload', () => {
  it('envia só os minutos', () => {
    expect(noticePayload(DEFAULT_CHANGE_NOTICE_MINUTES)).toEqual({ change_notice_minutes: 120 })
    expect(SELF_SERVICE_PATH).toBe('/clinic/self-service')
  })
})

describe('assistente', () => {
  it('simulação não envia modelo nem chave', () => {
    expect(assistantFormErrors('simulator', '')).toEqual({})
    expect(assistantFormErrors('simulator', '   ')).toEqual({})
    expect(assistantPayload('simulator', '   ')).toEqual({ provider: 'simulator', model: '' })
    expect(assistantFormErrors('simulator', 'echo').model).toMatch(/não usa um modelo/)
    expect(assistantPayload('simulator', 'echo')).toBeNull()
  })

  it('claude e gemini exigem identificador e recusam chave', () => {
    expect(assistantPayload('claude', ' claude-sonnet-4-5 ')).toEqual({
      provider: 'claude', model: 'claude-sonnet-4-5'
    })
    expect(assistantPayload('gemini', 'gemini-2.5-flash')).toEqual({
      provider: 'gemini', model: 'gemini-2.5-flash'
    })
    expect(assistantFormErrors('claude', '').model).toMatch(/Informe o identificador/)
    expect(assistantFormErrors('gemini', '   ').model).toMatch(/Informe o identificador/)
    expect(assistantFormErrors('claude', 'sk-ant-secret').model).toMatch(/sem chave/)
    expect(assistantFormErrors('gemini', 'AIzaSySecret').model).toMatch(/sem chave/)
    expect(assistantFormErrors('claude', 'my_api_key').model).toMatch(/sem chave/)
    expect(assistantFormErrors('gemini', 'bearer-token').model).toMatch(/sem chave/)
    expect(assistantFormErrors('claude', 'claude sonnet').model).toMatch(/sem chave/)
    expect(assistantFormErrors('claude', 'm'.repeat(129)).model).toMatch(/sem chave/)
    expect(assistantPayload('claude', 'm')).toEqual({ provider: 'claude', model: 'm' })
    expect(assistantPayload('gemini', 'm'.repeat(128))?.model).toHaveLength(128)
  })

  it('select só aceita os três provedores', () => {
    expect(selectedProvider('claude')).toBe('claude')
    expect(selectedProvider('gemini')).toBe('gemini')
    expect(selectedProvider('simulator')).toBe('simulator')
    expect(selectedProvider(undefined)).toBe('simulator')
    expect(selectedProvider('openai')).toBe('simulator')
    expect(selectedProvider('')).toBe('simulator')
  })

  it('provedor desconhecido não vira payload', () => {
    expect(assistantFormErrors('openai', 'gpt').provider).toMatch(/Claude ou Gemini/)
    expect(assistantFormErrors('Claude', 'm').provider).toBeTruthy()
    expect(assistantPayload('openai', 'gpt')).toBeNull()
    expect(ASSISTANT_SETTINGS_PATH).toBe('/clinic/assistant')
  })
})

describe('toAttendanceForm', () => {
  it('monta horas, minutos e a escolha gravada', () => {
    expect(toAttendanceForm(
      { change_notice_minutes: 90 },
      { provider: 'gemini', model: 'gemini-2.5-flash', integration: { state: 'missing_credentials', channel_active: false } }
    )).toEqual({ hours: '1', minutes: '30', provider: 'gemini', model: 'gemini-2.5-flash' })
  })
})

function settings(
  provider: AssistantSettings['provider'],
  model: string,
  state: AssistantSettings['integration']['state'],
  channelActive = false
): AssistantSettings {
  return { provider, model, integration: { state, channel_active: channelActive } }
}

describe('integrationStatus', () => {
  it('simulação: sem chave, sem chamada externa, canal desligado', () => {
    const status = integrationStatus(settings('simulator', '', 'simulator'))
    expect(status.title).toBe('Simulação')
    expect(status.color).toBe('info')
    expect(status.description).toContain('usa o simulador')
    expect(status.description).toContain('sem chamada externa')
    expect(status.description).toContain('O canal de WhatsApp não está ativo e salvar não o ativa.')
  })

  it('provedor sem chave no servidor: encaminha à recepção e diz qual provedor', () => {
    const claude = integrationStatus(settings('claude', 'claude-sonnet-4-5', 'missing_credentials'))
    expect(claude.title).toBe('Claude escolhido, sem chave no servidor')
    expect(claude.color).toBe('warning')
    expect(claude.description).toContain('Claude, modelo claude-sonnet-4-5')
    expect(claude.description).toContain('não tem a chave do Claude')
    expect(claude.description).toContain('encaminha a conversa à recepção')
    const gemini = integrationStatus(settings('gemini', 'gemini-2.5-flash', 'missing_credentials'))
    expect(gemini.title).toBe('Gemini escolhido, sem chave no servidor')
    expect(gemini.description).toContain('Gemini, modelo gemini-2.5-flash')
  })

  it('chave no servidor: ainda assim canal não ativado e sem chamada paga', () => {
    const status = integrationStatus(settings('gemini', 'gemini-2.5-flash', 'credentials_present'))
    expect(status.title).toBe('Gemini escolhido, canal não ativado')
    expect(status.description).toContain('tem a chave do Gemini')
    expect(status.description).toContain('nenhuma chamada paga é feita')
    expect(status.description).toContain('não está ativo')
  })

  it('só diz canal ativo quando o servidor diz', () => {
    const active = integrationStatus(settings('simulator', '', 'simulator', true))
    expect(active.description).toContain('O canal de WhatsApp está ativo.')
    expect(active.description).not.toContain('não está ativo')
  })

  it('cada estado tem cor e ícone próprios', () => {
    const look = (state: AssistantSettings['integration']['state']) => {
      const { color, icon } = integrationStatus(settings('claude', 'm', state))
      return { color, icon }
    }
    expect(look('simulator')).toEqual({ color: 'info', icon: 'i-lucide-flask-conical' })
    expect(look('credentials_present')).toEqual({ color: 'warning', icon: 'i-lucide-plug-zap' })
    expect(look('missing_credentials')).toEqual({ color: 'warning', icon: 'i-lucide-key-round' })
  })

  it('nunca menciona a chave em si', () => {
    for (const state of ['simulator', 'missing_credentials', 'credentials_present'] as const) {
      const status = integrationStatus(settings('claude', 'claude-sonnet-4-5', state))
      expect(`${status.title} ${status.description}`).not.toMatch(/sk-|api_key|bearer/i)
    }
  })
})
