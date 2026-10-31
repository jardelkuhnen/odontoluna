import type { ApiResponse, ClinicInput, ClinicProfile, DocumentType } from '~/types/api'
import { formatCEP, formatCNPJ, formatCPF, formatPhone } from '~/utils/format'

export const DOCUMENT_TYPE_LABEL: Record<DocumentType, string> = {
  cnpj: 'CNPJ',
  cpf: 'CPF'
}

/**
 * Fusos do Brasil aceitos pela API (api/internal/clinics/model.go), do leste
 * para o oeste. O Brasil não tem horário de verão desde 2019.
 */
export const TIMEZONE_OPTIONS: { value: string, label: string }[] = [
  { value: 'America/Noronha', label: 'Fernando de Noronha (UTC−2)' },
  { value: 'America/Sao_Paulo', label: 'Brasília / São Paulo (UTC−3)' },
  { value: 'America/Bahia', label: 'Salvador (UTC−3)' },
  { value: 'America/Recife', label: 'Recife (UTC−3)' },
  { value: 'America/Fortaleza', label: 'Fortaleza (UTC−3)' },
  { value: 'America/Maceio', label: 'Maceió (UTC−3)' },
  { value: 'America/Belem', label: 'Belém (UTC−3)' },
  { value: 'America/Santarem', label: 'Santarém (UTC−3)' },
  { value: 'America/Araguaina', label: 'Araguaína (UTC−3)' },
  { value: 'America/Campo_Grande', label: 'Campo Grande (UTC−4)' },
  { value: 'America/Cuiaba', label: 'Cuiabá (UTC−4)' },
  { value: 'America/Manaus', label: 'Manaus (UTC−4)' },
  { value: 'America/Porto_Velho', label: 'Porto Velho (UTC−4)' },
  { value: 'America/Boa_Vista', label: 'Boa Vista (UTC−4)' },
  { value: 'America/Rio_Branco', label: 'Rio Branco (UTC−5)' },
  { value: 'America/Eirunepe', label: 'Eirunepé (UTC−5)' }
]

/** CPF ou CNPJ com a máscara do tipo. */
export function formatDocument(type: DocumentType, value: string | null | undefined): string {
  return type === 'cnpj' ? formatCNPJ(value) : formatCPF(value)
}

/**
 * Endereço em linhas para exibição (impressos): "Rua, nº, complemento",
 * "Bairro", "Cidade/UF · CEP". Partes em branco somem; sem nada, lista vazia.
 */
export function clinicAddressLines(c: ClinicProfile): string[] {
  const join = (parts: (string | null)[], sep: string) =>
    parts.map(p => p?.trim() ?? '').filter(Boolean).join(sep)
  const cityState = join([c.city, c.state], '/')
  return [
    join([c.street, c.number, c.complement], ', '),
    join([c.district], ''),
    join([cityState, c.zip_code ? formatCEP(c.zip_code) : null], ' · ')
  ].filter(Boolean)
}

// --- Formulário ---------------------------------------------------------

/** Estado do formulário: tudo texto, exceto o tipo de documento. */
export type ClinicForm = { [K in keyof ClinicInput]: K extends 'document_type' ? DocumentType : string }

/** Preenche o formulário; documentos e telefone aparecem com máscara. */
export function clinicToForm(c: ClinicProfile): ClinicForm {
  return {
    legal_name: c.legal_name ?? '',
    trade_name: c.trade_name,
    document_type: c.document_type,
    document: formatDocument(c.document_type, c.document),
    cro_responsible: c.cro_responsible ?? '',
    email: c.email ?? '',
    phone: formatPhone(c.phone),
    zip_code: formatCEP(c.zip_code),
    street: c.street ?? '',
    number: c.number ?? '',
    complement: c.complement ?? '',
    district: c.district ?? '',
    city: c.city ?? '',
    state: c.state ?? '',
    timezone: c.timezone
  }
}

/** Corpo da API: textos sem espaços nas pontas; opcional vazio vira null. */
export function formToClinicInput(form: ClinicForm): ClinicInput {
  const opt = (v: string) => v.trim() || null
  return {
    legal_name: opt(form.legal_name),
    trade_name: form.trade_name.trim(),
    document_type: form.document_type,
    document: form.document.trim(),
    cro_responsible: opt(form.cro_responsible),
    email: opt(form.email),
    phone: opt(form.phone),
    zip_code: opt(form.zip_code),
    street: opt(form.street),
    number: opt(form.number),
    complement: opt(form.complement),
    district: opt(form.district),
    city: opt(form.city),
    state: opt(form.state),
    timezone: form.timezone
  }
}

/** Campos obrigatórios em branco; o formato é validado pela API. */
export function clinicFormErrors(form: ClinicForm): Record<string, string> {
  const errors: Record<string, string> = {}
  if (!form.trade_name.trim()) errors.trade_name = 'Campo obrigatório'
  if (!form.document.trim()) errors.document = 'Campo obrigatório'
  return errors
}

// --- API ----------------------------------------------------------------

/** Dados da clínica do token (`/clinic`): leitura para todos, alteração só admin. */
export function useClinic() {
  const { get, put } = useApi()
  const auth = useAuth()

  return {
    get: async () => (await get<ApiResponse<ClinicProfile>>('/clinic')).data,
    update: async (input: ClinicInput) => {
      const clinic = (await put<ApiResponse<ClinicProfile>>('/clinic', input)).data
      // O cabeçalho mostra o nome fantasia da sessão.
      auth.setClinic({ id: clinic.id, trade_name: clinic.trade_name })
      return clinic
    }
  }
}
