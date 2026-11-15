import type { PaymentMethod } from '~/types/api'

// Espelha api/internal/payables/dto.go. Dinheiro em centavos; datas `YYYY-MM-DD`.

export type PayableCategory = 'rent' | 'payroll' | 'taxes' | 'materials' | 'lab' | 'utilities' | 'other'

export type PayableRecurrence = 'none' | 'weekly' | 'monthly' | 'yearly'

/** Situação da conta, calculada pela API com "hoje" em America/Sao_Paulo. */
export type PayableStatus = 'overdue' | 'due_today' | 'upcoming' | 'paid'

/** Filtro de situação da lista (`?status=`). */
export type PayableStatusFilter = 'open' | 'overdue' | 'paid' | 'all'

/** Filtro de vencimento da lista (`?due=`). */
export type PayableDueFilter = '7d' | '30d' | 'month' | 'all'

export interface PayableAttachment {
  name: string
  content_type: string
  size_bytes: number
}

export interface Payable {
  id: string
  description: string
  supplier: string | null
  category: PayableCategory
  amount_cents: number
  due_date: string
  method: PaymentMethod | null
  recurrence: PayableRecurrence
  notes: string | null
  status: PayableStatus
  /** Atraso ou prazo em dias; 0 na conta paga. */
  days: number
  paid_at: string | null
  paid_by: string | null
  created_by: string
  previous_id: string | null
  attachment: PayableAttachment | null
  created_at: string
}

/** Corpo de POST /payables. */
export interface PayableInput {
  description: string
  supplier?: string
  category: PayableCategory
  amount_cents: number
  due_date: string
  method?: PaymentMethod
  recurrence: PayableRecurrence
  notes?: string
}

/** Quantidade e soma de um grupo da lista. */
export interface PayableGroupTotal {
  count: number
  total_cents: number
}

export interface PayableGroups {
  overdue: PayableGroupTotal
  due_today: PayableGroupTotal
  upcoming: PayableGroupTotal
  paid: PayableGroupTotal
}

export interface PayableCategoryTotal {
  category: PayableCategory
  total_cents: number
}

/**
 * Os indicadores e `by_category` não dependem dos filtros; `groups` segue o
 * filtro (conjunto inteiro, não só a página).
 */
export interface PayableSummary {
  overdue_count: number
  overdue_cents: number
  due_today_cents: number
  next_7_days_cents: number
  paid_month_cents: number
  planned_month_cents: number
  groups: PayableGroups
  by_category: PayableCategoryTotal[]
}

export interface PayableAttachmentUpload {
  upload_url: string
  expires_at: string
}

/** Filtros da lista, do resumo e da exportação. */
export interface PayableFilter {
  status: PayableStatusFilter
  due: PayableDueFilter
  /** '' = todas as categorias. */
  category: PayableCategory | ''
  q: string
}
