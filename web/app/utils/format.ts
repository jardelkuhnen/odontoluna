// Formatação para exibição no padrão brasileiro (AGENTS.md §8, §10).
// Documentos chegam da API sem pontuação; datas em `YYYY-MM-DD` ou RFC 3339.
// Valor fora do formato esperado é devolvido como veio, para não esconder dado.

const TIME_ZONE = 'America/Sao_Paulo'

/**
 * Formata centavos como Real (`150000` → `R$ 1.500,00`).
 * Dinheiro trafega sempre em centavos inteiros (AGENTS.md §8).
 */
export function formatMoney(cents: number): string {
  return new Intl.NumberFormat('pt-BR', { style: 'currency', currency: 'BRL' })
    .format(cents / 100)
}

type Text = string | null | undefined

function mask(value: Text, pattern: RegExp, replacement: string): string {
  if (!value) return ''
  return pattern.test(value) ? value.replace(pattern, replacement) : value
}

/** `52998224725` → `529.982.247-25` */
export function formatCPF(value: Text): string {
  return mask(value, /^(\d{3})(\d{3})(\d{3})(\d{2})$/, '$1.$2.$3-$4')
}

/**
 * `52998224725` → `***.982.247-**`: só o miolo aparece, para listas e buscas
 * onde o documento inteiro seria exposição desnecessária. Diferente dos
 * demais formatadores, valor fora do formato vira '' (nunca devolve o CPF cru).
 */
export function maskCPF(value: Text): string {
  const m = /^\d{3}(\d{3})(\d{3})\d{2}$/.exec(value ?? '')
  return m ? `***.${m[1]}.${m[2]}-**` : ''
}

/** `11222333000181` → `11.222.333/0001-81`; aceita o CNPJ alfanumérico. */
export function formatCNPJ(value: Text): string {
  return mask(value, /^([0-9A-Z]{2})([0-9A-Z]{3})([0-9A-Z]{3})([0-9A-Z]{4})(\d{2})$/, '$1.$2.$3/$4-$5')
}

/** `01310100` → `01310-100` */
export function formatCEP(value: Text): string {
  return mask(value, /^(\d{5})(\d{3})$/, '$1-$2')
}

/**
 * Celular `11987654321` → `(11) 98765-4321`; fixo `1134567890` → `(11) 3456-7890`.
 * A API guarda com o código do país (`5511987654321`), que não é exibido.
 */
export function formatPhone(value: Text): string {
  return mask(value, /^(?:55)?(\d{2})(\d{4,5})(\d{4})$/, '($1) $2-$3')
}

const DATE_ONLY = /^(\d{4})-(\d{2})-(\d{2})$/

function parseInstant(value: string): Date | null {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? null : date
}

/**
 * Data sem hora `1988-03-12` → `12/03/1988`, sem conversão de fuso.
 * Um instante RFC 3339 mostra a data no fuso de São Paulo.
 */
export function formatDate(value: Text): string {
  if (!value) return ''
  const dateOnly = DATE_ONLY.exec(value)
  if (dateOnly) return `${dateOnly[3]}/${dateOnly[2]}/${dateOnly[1]}`
  const date = parseInstant(value)
  if (!date) return value
  return new Intl.DateTimeFormat('pt-BR', { timeZone: TIME_ZONE, dateStyle: 'short' }).format(date)
}

/** Instante RFC 3339 → `12/03/2026 14:30` no fuso de São Paulo. */
export function formatDateTime(value: Text): string {
  if (!value) return ''
  const date = parseInstant(value)
  if (!date) return value
  return new Intl.DateTimeFormat('pt-BR', {
    timeZone: TIME_ZONE,
    dateStyle: 'short',
    timeStyle: 'short'
  }).format(date).replace(', ', ' ')
}
