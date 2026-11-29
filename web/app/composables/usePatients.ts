import type { Anamnesis, AnamnesisInput, ApiList, ApiResponse, Patient, PatientInput, Sex } from '~/types/api'
import { formatCEP, formatCPF, formatPhone } from '~/utils/format'

export const PATIENTS_PAGE_SIZE = 20

export const SEX_LABEL: Record<Sex, string> = {
  female: 'Feminino',
  male: 'Masculino',
  other: 'Outro'
}

export const UF_OPTIONS = [
  'AC', 'AL', 'AP', 'AM', 'BA', 'CE', 'DF', 'ES', 'GO', 'MA', 'MT', 'MS', 'MG', 'PA',
  'PB', 'PR', 'PE', 'PI', 'RJ', 'RN', 'RS', 'RO', 'RR', 'SC', 'SP', 'SE', 'TO'
] as const

/** Nome exibido: o nome social, quando houver, tem precedência sobre o civil. */
export function patientDisplayName(p: Pick<Patient, 'full_name' | 'social_name'>): string {
  return p.social_name || p.full_name
}

/** Iniciais do primeiro e do último nome (`Maria da Silva` → `MS`). */
export function patientInitials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean)
  if (!words.length) return '?'
  const first = words[0]![0]!
  const last = words.length > 1 ? words[words.length - 1]![0]! : ''
  return (first + last).toUpperCase()
}

/** Hoje em `YYYY-MM-DD` no fuso da clínica (AGENTS.md §8). */
export function todayInSaoPaulo(now: Date): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'America/Sao_Paulo' }).format(now)
}

/** Idade em anos completos; datas em `YYYY-MM-DD`. Sem data ou inválida → null. */
export function patientAge(birthDate: string | null, today: string): number | null {
  const b = /^(\d{4})-(\d{2})-(\d{2})$/.exec(birthDate ?? '')
  const t = /^(\d{4})-(\d{2})-(\d{2})$/.exec(today)
  if (!b || !t) return null
  let years = Number(t[1]) - Number(b[1])
  if (`${t[2]}${t[3]}` < `${b[2]}${b[3]}`) years--
  return years < 0 ? null : years
}

/** Telefone com o código do país (`5511987654321`, como a API guarda). */
function withCountryCode(phone: string): string {
  const digits = phone.replace(/\D/g, '')
  return digits.length <= 11 ? `55${digits}` : digits
}

/** Link do WhatsApp para um telefone brasileiro. */
export function whatsappUrl(phone: string): string {
  return `https://wa.me/${withCountryCode(phone)}`
}

/** Link para ligar (`tel:+5511987654321`). */
export function telUrl(phone: string): string {
  return `tel:+${withCountryCode(phone)}`
}

/**
 * Link `mailto:`. Só a parte antes do último @ é codificada: `?`, `#` e `%`
 * são válidos ali e, crus, virariam parâmetro do link; `%40` no lugar do @
 * não funciona em todo cliente de e-mail.
 */
export function mailtoUrl(email: string): string {
  const at = email.lastIndexOf('@')
  if (at < 0) return `mailto:${encodeURIComponent(email)}`
  return `mailto:${encodeURIComponent(email.slice(0, at))}${email.slice(at)}`
}

/** Endereço em linhas: logradouro, bairro, cidade/UF e CEP. */
export function patientAddressLines(p: Pick<Patient,
  'street' | 'number' | 'complement' | 'district' | 'city' | 'state' | 'zip_code'>): string[] {
  const street = [p.street, p.number, p.complement].filter(Boolean).join(', ')
  const city = [p.city, p.state].filter(Boolean).join(' - ')
  const cep = p.zip_code ? `CEP ${formatCEP(p.zip_code)}` : ''
  return [street, p.district ?? '', city, cep].filter(Boolean)
}

// --- Formulário ---------------------------------------------------------

/** Estado do formulário: tudo texto; sexo vazio é "não informado". */
export type PatientForm = { [K in keyof PatientInput]: string }

export function emptyPatientForm(): PatientForm {
  return {
    full_name: '', social_name: '', cpf: '', birth_date: '', sex: '', phone: '',
    whatsapp: '', email: '', zip_code: '', street: '', number: '', complement: '',
    district: '', city: '', state: '', notes: '', guardian_name: '', guardian_cpf: '',
    guardian_phone: '', guardian_relationship: '', emergency_contact_name: '', emergency_contact_phone: ''
  }
}

/** Opções de parentesco do responsável legal (texto livre na API). */
export const GUARDIAN_RELATIONSHIPS = ['Mãe', 'Pai', 'Avó', 'Avô', 'Tutor legal', 'Outro'] as const

/** Menor de 18 anos em today (`YYYY-MM-DD`): exige responsável legal. Sem data: não é menor. */
export function isMinor(birthDate: string | null, today: string): boolean {
  const age = patientAge(birthDate, today)
  return age !== null && age < 18
}

/** Preenche o formulário de edição; documentos aparecem com máscara. */
export function patientToForm(p: Patient): PatientForm {
  return {
    full_name: p.full_name,
    social_name: p.social_name ?? '',
    cpf: formatCPF(p.cpf),
    birth_date: p.birth_date ?? '',
    sex: p.sex ?? '',
    phone: formatPhone(p.phone),
    whatsapp: formatPhone(p.whatsapp),
    email: p.email ?? '',
    zip_code: formatCEP(p.zip_code),
    street: p.street ?? '',
    number: p.number ?? '',
    complement: p.complement ?? '',
    district: p.district ?? '',
    city: p.city ?? '',
    state: p.state ?? '',
    notes: p.notes ?? '',
    guardian_name: p.guardian_name ?? '',
    guardian_cpf: formatCPF(p.guardian_cpf),
    guardian_phone: formatPhone(p.guardian_phone),
    guardian_relationship: p.guardian_relationship ?? '',
    emergency_contact_name: p.emergency_contact_name ?? '',
    emergency_contact_phone: formatPhone(p.emergency_contact_phone)
  }
}

/** Corpo da API: textos sem espaços nas pontas; campo vazio vira null. */
export function formToPatientInput(form: PatientForm): PatientInput {
  const opt = (v: string) => v.trim() || null
  return {
    full_name: form.full_name.trim(),
    social_name: opt(form.social_name),
    cpf: opt(form.cpf),
    birth_date: opt(form.birth_date),
    sex: (opt(form.sex) as Sex | null),
    phone: opt(form.phone),
    whatsapp: opt(form.whatsapp),
    email: opt(form.email),
    zip_code: opt(form.zip_code),
    street: opt(form.street),
    number: opt(form.number),
    complement: opt(form.complement),
    district: opt(form.district),
    city: opt(form.city),
    state: opt(form.state),
    notes: opt(form.notes),
    guardian_name: opt(form.guardian_name),
    guardian_cpf: opt(form.guardian_cpf),
    guardian_phone: opt(form.guardian_phone),
    guardian_relationship: opt(form.guardian_relationship),
    emergency_contact_name: opt(form.emergency_contact_name),
    emergency_contact_phone: opt(form.emergency_contact_phone)
  }
}

// --- Filtros da lista (sincronizados com a URL) -------------------------

export interface PatientListQuery {
  q: string
  archived: boolean
  page: number
}

type RouteQueryValue = string | null | undefined | (string | null)[]

function first(v: RouteQueryValue): string {
  return (Array.isArray(v) ? v[0] : v) ?? ''
}

/** Lê `?q=&status=archived&page=` da URL; valor inválido vira o padrão. */
export function parsePatientListQuery(query: Record<string, RouteQueryValue>): PatientListQuery {
  const page = Number.parseInt(first(query.page), 10)
  return {
    q: first(query.q).trim(),
    archived: first(query.status) === 'archived',
    page: Number.isInteger(page) && page > 1 ? page : 1
  }
}

/** Inverso de parsePatientListQuery; omite os valores padrão. */
export function patientListRouteQuery(s: PatientListQuery): Record<string, string> {
  const out: Record<string, string> = {}
  if (s.q) out.q = s.q
  if (s.archived) out.status = 'archived'
  if (s.page > 1) out.page = String(s.page)
  return out
}

// --- API ----------------------------------------------------------------

/** Cadastro de pacientes (`/patients`). Todos os papéis (AGENTS.md §7). */
export function usePatients() {
  const { get, post, put } = useApi()

  return {
    list: (s: PatientListQuery & { pageSize?: number }, signal?: AbortSignal) =>
      get<ApiList<Patient>>('/patients', {
        query: {
          q: s.q || undefined,
          archived: s.archived || undefined,
          page: s.page,
          page_size: s.pageSize ?? PATIENTS_PAGE_SIZE
        },
        signal
      }),
    get: async (id: string) => (await get<ApiResponse<Patient>>(`/patients/${id}`)).data,
    create: async (input: PatientInput) => (await post<ApiResponse<Patient>>('/patients', input)).data,
    update: async (id: string, input: PatientInput) =>
      (await put<ApiResponse<Patient>>(`/patients/${id}`, input)).data,
    archive: async (id: string) => (await post<ApiResponse<Patient>>(`/patients/${id}/archive`)).data,
    unarchive: async (id: string) => (await post<ApiResponse<Patient>>(`/patients/${id}/unarchive`)).data,
    /** Anamnese do paciente; null quando ainda não foi preenchida. */
    getAnamnesis: async (id: string) => (await get<ApiResponse<Anamnesis | null>>(`/patients/${id}/anamnesis`)).data,
    /** Grava a anamnese inteira (admin e dentista). */
    saveAnamnesis: async (id: string, input: AnamnesisInput) =>
      (await put<ApiResponse<Anamnesis>>(`/patients/${id}/anamnesis`, input)).data
  }
}
