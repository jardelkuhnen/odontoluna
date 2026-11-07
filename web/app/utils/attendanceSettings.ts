import type { AssistantSettings, SelfServiceSettings } from '~/types/api'

/** Igual a selfschedule.DefaultChangeNoticeMinutes (2 horas). */
export const DEFAULT_CHANGE_NOTICE_MINUTES = 120
/** Igual a selfschedule.MaxChangeNoticeMinutes (7 dias). */
export const MAX_CHANGE_NOTICE_MINUTES = 10080
export const MAX_NOTICE_HOURS = 168

export const SELF_SERVICE_PATH = '/clinic/self-service'
export const ASSISTANT_SETTINGS_PATH = '/clinic/assistant'

export type AssistantProvider = AssistantSettings['provider']

export const ASSISTANT_PROVIDERS: { value: AssistantProvider, label: string }[] = [
  { value: 'simulator', label: 'Simulação (sem chamada externa)' },
  { value: 'claude', label: 'Claude' },
  { value: 'gemini', label: 'Gemini' }
]

const MODEL_RE = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$/
const SECRET_RE = /sk-|aiza|api_key|bearer/i

export interface NoticeParts {
  hours: string
  minutes: string
}

export interface AttendanceForm {
  hours: string
  minutes: string
  provider: string
  model: string
}

/** Inteiro não negativo escrito só com dígitos. Vazio, sinal e decimal não valem. */
export function parseWhole(raw: string): number | null {
  const text = raw.trim()
  if (!/^\d{1,5}$/.test(text)) return null
  const n = Number(text)
  if (!Number.isSafeInteger(n)) return null
  return n
}

/** Horas e minutos para o formulário. Fora de 0..10080 volta ao padrão de 2 horas. */
export function splitNotice(total: number): NoticeParts {
  const safe = Number.isInteger(total) && total >= 0 && total <= MAX_CHANGE_NOTICE_MINUTES
    ? total
    : DEFAULT_CHANGE_NOTICE_MINUTES
  return { hours: String(Math.floor(safe / 60)), minutes: String(safe % 60) }
}

export function noticeFormErrors(hoursRaw: string, minutesRaw: string): Record<string, string> {
  const hours = parseWhole(hoursRaw)
  const minutes = parseWhole(minutesRaw)
  const errors: Record<string, string> = {}
  if (hours === null || hours > MAX_NOTICE_HOURS) {
    errors.hours = 'Informe as horas, de 0 a 168.'
  }
  if (minutes === null || minutes > 59) {
    errors.minutes = 'Informe os minutos, de 0 a 59.'
  }
  if (!errors.hours && !errors.minutes && hours !== null && minutes !== null && hours * 60 + minutes > MAX_CHANGE_NOTICE_MINUTES) {
    errors.minutes = 'O máximo é 7 dias (168 horas).'
  }
  return errors
}

/** Minutos totais, ou null se o formulário não passa na validação. */
export function noticeMinutes(hoursRaw: string, minutesRaw: string): number | null {
  if (Object.keys(noticeFormErrors(hoursRaw, minutesRaw)).length > 0) return null
  const hours = parseWhole(hoursRaw)
  const minutes = parseWhole(minutesRaw)
  if (hours === null || minutes === null) return null
  return hours * 60 + minutes
}

export function noticePayload(minutes: number): { change_notice_minutes: number } {
  return { change_notice_minutes: minutes }
}

/** Frase do prazo em dias, horas e minutos. */
export function noticeSummary(total: number): string {
  if (!Number.isInteger(total) || total < 0 || total > MAX_CHANGE_NOTICE_MINUTES) {
    return 'Informe um prazo entre 0 minutos e 7 dias.'
  }
  if (total === 0) {
    return 'Sem antecedência mínima: o paciente pode cancelar ou remarcar até o horário de início da consulta.'
  }
  return `O paciente pode cancelar ou remarcar até ${formatDuration(total)} antes do início da consulta.`
}

function formatDuration(total: number): string {
  const days = Math.floor(total / 1440)
  const hours = Math.floor((total % 1440) / 60)
  const minutes = total % 60
  const parts: string[] = []
  if (days === 1) parts.push('1 dia')
  else if (days > 1) parts.push(`${days} dias`)
  if (hours === 1) parts.push('1 hora')
  else if (hours > 1) parts.push(`${hours} horas`)
  if (minutes === 1) parts.push('1 minuto')
  else if (minutes > 1) parts.push(`${minutes} minutos`)
  if (parts.length === 1) return parts[0] ?? ''
  const last = parts.at(-1) ?? ''
  return `${parts.slice(0, -1).join(', ')} e ${last}`
}

export function isAssistantProvider(value: string): value is AssistantProvider {
  return ASSISTANT_PROVIDERS.some(item => item.value === value)
}

/** Valor do select. Provedor desconhecido aparece como simulação. */
export function selectedProvider(value: string | undefined): AssistantProvider {
  if (value !== undefined && isAssistantProvider(value)) return value
  return 'simulator'
}

export function assistantFormErrors(provider: string, model: string): Record<string, string> {
  const errors: Record<string, string> = {}
  if (!isAssistantProvider(provider)) {
    errors.provider = 'Escolha simulação, Claude ou Gemini.'
    return errors
  }
  const trimmed = model.trim()
  if (provider === 'simulator') {
    if (trimmed !== '') errors.model = 'A simulação não usa um modelo.'
    return errors
  }
  if (trimmed === '') {
    errors.model = 'Informe o identificador do modelo.'
    return errors
  }
  if (!MODEL_RE.test(trimmed) || SECRET_RE.test(trimmed)) {
    errors.model = 'Use o identificador do modelo, sem chave de API.'
  }
  return errors
}

export function assistantPayload(provider: string, model: string): { provider: AssistantProvider, model: string } | null {
  if (!isAssistantProvider(provider) || Object.keys(assistantFormErrors(provider, model)).length > 0) return null
  return { provider, model: provider === 'simulator' ? '' : model.trim() }
}

export function toAttendanceForm(notice: SelfServiceSettings, assistant: AssistantSettings): AttendanceForm {
  const parts = splitNotice(notice.change_notice_minutes)
  return {
    hours: parts.hours,
    minutes: parts.minutes,
    provider: assistant.provider,
    model: assistant.model
  }
}

export interface IntegrationStatus {
  title: string
  description: string
  color: 'info' | 'warning' | 'success'
  icon: string
}

function providerLabel(provider: AssistantProvider): string {
  return provider === 'claude' ? 'Claude' : 'Gemini'
}

/**
 * Texto do estado salvo da integração. Vem do servidor (`integration`), não
 * do formulário: só diz o que a clínica tem gravado e o que o servidor faria.
 * Nunca afirma canal ativo se o servidor não disser.
 */
export function integrationStatus(settings: AssistantSettings): IntegrationStatus {
  const channel = settings.integration.channel_active
    ? 'O canal de WhatsApp está ativo.'
    : 'O canal de WhatsApp não está ativo e salvar não o ativa.'
  if (settings.integration.state === 'simulator') {
    return {
      title: 'Simulação',
      description: `O atendimento desta clínica usa o simulador: sem chave, sem chamada externa e sem custo. ${channel}`,
      color: 'info',
      icon: 'i-lucide-flask-conical'
    }
  }
  const name = providerLabel(settings.provider)
  const chosen = `${name}, modelo ${settings.model}`
  if (settings.integration.state === 'credentials_present') {
    return {
      title: `${name} escolhido, canal não ativado`,
      description: `${chosen}. O servidor tem a chave do ${name}, mas o canal não entrega conversas ao atendimento: nenhuma chamada paga é feita. ${channel}`,
      color: 'warning',
      icon: 'i-lucide-plug-zap'
    }
  }
  return {
    title: `${name} escolhido, sem chave no servidor`,
    description: `${chosen}. O servidor não tem a chave do ${name}: o atendimento não chama o provedor e encaminha a conversa à recepção. ${channel}`,
    color: 'warning',
    icon: 'i-lucide-key-round'
  }
}
