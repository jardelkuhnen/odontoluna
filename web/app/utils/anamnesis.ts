/**
 * Anamnese e alertas clínicos do paciente (JBK-164). A severidade de cada
 * item decide o que vai para o `PatientAlertsBanner` (design-system §7.1):
 * crítico = danger, atenção = warning, sem severidade = só no card.
 */
import type { Anamnesis, AnamnesisCondition, AnamnesisInput, AsaStatus, Role } from '~/types/api'

export type AlertSeverity = 'danger' | 'warning'

export interface ConditionOption {
  value: AnamnesisCondition
  label: string
  /** null: aparece só no card da anamnese, não no banner. */
  severity: AlertSeverity | null
}

/** Condições na ordem da API e do formulário. */
export const CONDITION_OPTIONS: ConditionOption[] = [
  { value: 'hypertension', label: 'Hipertensão', severity: 'warning' },
  { value: 'diabetes', label: 'Diabetes', severity: 'warning' },
  { value: 'heart_disease', label: 'Cardiopatia', severity: 'danger' },
  { value: 'bleeding_disorder', label: 'Distúrbio de coagulação', severity: 'danger' },
  { value: 'anticoagulants', label: 'Usa anticoagulante', severity: 'danger' },
  { value: 'bisphosphonates', label: 'Usa bisfosfonato', severity: 'danger' },
  { value: 'pregnant', label: 'Gestante', severity: 'warning' },
  { value: 'lactating', label: 'Lactante', severity: null },
  { value: 'pacemaker', label: 'Marca-passo', severity: null },
  { value: 'hepatitis', label: 'Hepatite', severity: null },
  { value: 'hiv', label: 'HIV', severity: null },
  { value: 'smoker', label: 'Fumante', severity: null }
]

export const CONDITION_LABEL = Object.fromEntries(
  CONDITION_OPTIONS.map(c => [c.value, c.label])
) as Record<AnamnesisCondition, string>

export interface AsaOption { value: AsaStatus, label: string, description: string, short: string }

export const ASA_OPTIONS: AsaOption[] = [
  { value: 'I', label: 'ASA I', description: 'paciente saudável', short: 'Saudável' },
  { value: 'II', label: 'ASA II', description: 'doença sistêmica leve', short: 'Doença leve' },
  { value: 'III', label: 'ASA III', description: 'doença sistêmica grave', short: 'Doença grave' },
  { value: 'IV', label: 'ASA IV', description: 'risco constante à vida', short: 'Risco à vida' }
]

/** Severidade da classificação ASA no banner: II atenção, III e IV crítico. */
export function asaSeverity(asa: AsaStatus): AlertSeverity | null {
  if (asa === 'III' || asa === 'IV') return 'danger'
  return asa === 'II' ? 'warning' : null
}

/** "ASA II · doença sistêmica leve". */
export function asaText(asa: AsaStatus): string {
  const o = ASA_OPTIONS.find(x => x.value === asa)
  return o ? `${o.label} · ${o.description}` : asa
}

/** Alergias comuns, oferecidas como atalho no formulário. */
export const ALLERGY_PRESETS = ['Penicilina', 'Dipirona', 'Anestésico local', 'Látex', 'AINEs'] as const

export interface PatientAlerts {
  /** Faixa crítica: alergias no título, contraindicações e ASA III/IV nos chips. */
  danger: { title: string, chips: string[], quick: string } | null
  /** Faixa de atenção: gestação, diabetes, hipertensão, ASA II. */
  warning: { chips: string[] } | null
}

function conditionsBy(conditions: AnamnesisCondition[], severity: AlertSeverity): string[] {
  return CONDITION_OPTIONS
    .filter(c => c.severity === severity && conditions.includes(c.value))
    .map(c => c.label)
}

/**
 * O que a anamnese mostra no banner; sem nenhum alerta, as duas faixas são
 * null. Aceita payload parcial: campo ausente conta como vazio.
 */
export function patientAlerts(a: Partial<Anamnesis>): PatientAlerts {
  const conditions = a.conditions ?? []
  const allergies = a.allergies ?? []
  const dangerChips = conditionsBy(conditions, 'danger')
  const warningChips = conditionsBy(conditions, 'warning')
  const asa = a.asa_status ? asaSeverity(a.asa_status) : null
  if (asa === 'danger') dangerChips.push(`ASA ${a.asa_status}`)
  if (asa === 'warning') warningChips.push(`ASA ${a.asa_status}`)
  const quick = (a.clinical_alerts ?? '').trim()
  const hasAllergy = allergies.length > 0
  const danger = hasAllergy || dangerChips.length > 0 || quick !== ''
    ? { title: hasAllergy ? `Alergia: ${allergies.join(', ')}` : 'Contraindicação', chips: dangerChips, quick }
    : null
  return { danger, warning: warningChips.length ? { chips: warningChips } : null }
}

/** Resumo de uma linha da faixa crítica ("Alergia: Látex · Usa anticoagulante · +1 atenção"). */
export function alertsSummary(alerts: PatientAlerts): string {
  const parts: string[] = []
  if (alerts.danger) parts.push(alerts.danger.title, ...alerts.danger.chips)
  if (alerts.warning) {
    if (parts.length) parts.push(`+${alerts.warning.chips.length} atenção`)
    else parts.push(`Atenção: ${alerts.warning.chips.join(', ')}`)
  }
  return parts.join(' · ')
}

// --- Formulário ---------------------------------------------------------

export interface AnamnesisForm {
  /** Atalhos de ALLERGY_PRESETS marcados. */
  presetAllergies: string[]
  /** Demais alergias, separadas por vírgula. */
  otherAllergies: string
  conditions: AnamnesisCondition[]
  medications: string
  asa_status: AsaStatus
  clinical_alerts: string
  notes: string
}

function presetOf(allergy: string): string | undefined {
  const key = allergy.trim().toLowerCase()
  return ALLERGY_PRESETS.find(p => p.toLowerCase() === key)
}

/** Preenche o formulário; alergia igual a um atalho (sem diferenciar maiúsculas) marca o atalho. */
export function anamnesisToForm(a: Anamnesis | null): AnamnesisForm {
  const presets: string[] = []
  const others: string[] = []
  for (const allergy of a?.allergies ?? []) {
    const p = presetOf(allergy)
    if (p) presets.push(p)
    else others.push(allergy)
  }
  return {
    presetAllergies: presets,
    otherAllergies: others.join(', '),
    conditions: [...(a?.conditions ?? [])],
    medications: a?.medications ?? '',
    asa_status: a?.asa_status ?? 'I',
    clinical_alerts: a?.clinical_alerts ?? '',
    notes: a?.notes ?? ''
  }
}

/** Corpo da API: atalhos na ordem da lista, depois as outras (vírgula ou ponto e vírgula). */
export function formToAnamnesisInput(f: AnamnesisForm): AnamnesisInput {
  const presets = ALLERGY_PRESETS.filter(p => f.presetAllergies.includes(p))
  const others = f.otherAllergies.split(/[,;]/).map(s => s.trim()).filter(Boolean)
  return {
    allergies: [...presets, ...others],
    conditions: CONDITION_OPTIONS.map(c => c.value).filter(c => f.conditions.includes(c)),
    medications: f.medications.trim(),
    asa_status: f.asa_status,
    clinical_alerts: f.clinical_alerts.trim(),
    notes: f.notes.trim()
  }
}

/** Liga ou desliga um item da lista, sem alterar a original. */
export function toggleItem<T>(list: T[], item: T): T[] {
  return list.includes(item) ? list.filter(x => x !== item) : [...list, item]
}

/** Quem pode editar a anamnese (AGENTS.md §7). */
export const ANAMNESIS_EDIT_ROLES: Role[] = ['admin', 'dentist']
