// Tipos da API, espelhando os DTOs do backend (api/internal/*/dto.go).

/** Papéis fixos (AGENTS.md §7). */
export type Role = 'admin' | 'dentist' | 'reception'

/** {"data": ...} */
export interface ApiResponse<T> {
  data: T
}

/** {"data": [...], "meta": {...}} */
export interface ApiList<T> {
  data: T[]
  meta: PageMeta
}

export interface PageMeta {
  page: number
  page_size: number
  total: number
}

/** {"error": {...}} */
export interface ApiErrorBody {
  error: {
    code: string
    message: string
    fields?: Record<string, string>
  }
}

// authhttp

export interface User {
  id: string
  name: string
  email: string
  role: Role
  cro: string | null
}

export interface Clinic {
  id: string
  trade_name: string
}

/** `data` de POST /auth/login e /auth/refresh. */
export interface Session {
  access_token: string
  refresh_token: string
  expires_in: number
  user: User
}

/** `data` de GET /me. */
export interface Me {
  user: User
  clinic: Clinic
}

// patients

export type Sex = 'female' | 'male' | 'other'

/** `data` de GET/POST/PUT /patients. Documentos e telefones sem pontuação. */
export interface Patient {
  id: string
  full_name: string
  social_name: string | null
  cpf: string | null
  /** YYYY-MM-DD */
  birth_date: string | null
  sex: Sex | null
  phone: string | null
  whatsapp: string | null
  email: string | null
  zip_code: string | null
  street: string | null
  number: string | null
  complement: string | null
  district: string | null
  city: string | null
  state: string | null
  notes: string | null
  /** Responsável legal: obrigatório (nome e CPF ou telefone) para menor de 18 anos. */
  guardian_name: string | null
  guardian_cpf: string | null
  guardian_phone: string | null
  guardian_relationship: string | null
  emergency_contact_name: string | null
  emergency_contact_phone: string | null
  archived_at: string | null
  created_at: string
  updated_at: string
}

/** Corpo de POST e PUT /patients. Documentos e telefones com ou sem máscara. */
export type PatientInput = Pick<Patient,
  'full_name' | 'social_name' | 'cpf' | 'birth_date' | 'sex' | 'phone' | 'whatsapp'
  | 'email' | 'zip_code' | 'street' | 'number' | 'complement' | 'district' | 'city'
  | 'state' | 'notes' | 'guardian_name' | 'guardian_cpf' | 'guardian_phone'
  | 'guardian_relationship' | 'emergency_contact_name' | 'emergency_contact_phone'>

/** Condição sistêmica da anamnese (espelha `patients.Condition`). */
export type AnamnesisCondition
  = | 'hypertension' | 'diabetes' | 'heart_disease' | 'bleeding_disorder' | 'hepatitis' | 'hiv'
    | 'pregnant' | 'lactating' | 'smoker' | 'bisphosphonates' | 'anticoagulants' | 'pacemaker'

export type AsaStatus = 'I' | 'II' | 'III' | 'IV'

/** GET/PUT /patients/{id}/anamnesis; o GET devolve null sem anamnese. */
export interface Anamnesis {
  patient_id: string
  allergies: string[]
  conditions: AnamnesisCondition[]
  medications: string
  asa_status: AsaStatus
  clinical_alerts: string
  notes: string
  updated_by: string
  updated_by_name: string
  updated_at: string
}

/** Corpo de PUT /patients/{id}/anamnesis. */
export type AnamnesisInput = Pick<Anamnesis,
  'allergies' | 'conditions' | 'medications' | 'asa_status' | 'clinical_alerts' | 'notes'>

// signup

export type DocumentType = 'cnpj' | 'cpf'

/** Corpo de POST /auth/signup. */
export interface SignupInput {
  clinic: {
    trade_name: string
    document_type: DocumentType
    document: string
  }
  admin: {
    name: string
    email: string
    password: string
  }
}

/** `data` de POST /auth/signup. */
export interface SignupResult {
  clinic: { id: string, trade_name: string }
  admin: { id: string, name: string, email: string }
}

// clinics

/** `data` de GET/PUT /clinic. Documento, telefone e CEP sem pontuação. */
export interface ClinicProfile {
  id: string
  legal_name: string | null
  trade_name: string
  document_type: DocumentType
  document: string
  cro_responsible: string | null
  email: string | null
  phone: string | null
  zip_code: string | null
  street: string | null
  number: string | null
  complement: string | null
  district: string | null
  city: string | null
  state: string | null
  /** Fuso IANA do Brasil (`America/Sao_Paulo`). */
  timezone: string
  created_at: string
  updated_at: string
}

/** Corpo de PUT /clinic: substitui todos os campos editáveis. */
export type ClinicInput = Omit<ClinicProfile, 'id' | 'created_at' | 'updated_at'>

/** `data` de GET/PUT /clinic/self-service. Minutos de antecedência (0 a 10080). */
export interface SelfServiceSettings {
  change_notice_minutes: number
}

/**
 * O que o servidor faz com a escolha: `simulator` (sem chave, sem rede),
 * `missing_credentials` (provedor sem chave no servidor: a conversa iria à
 * recepção) ou `credentials_present` (chave no servidor; nada é chamado
 * enquanto o canal não for ativado).
 */
export type AssistantIntegrationState = 'simulator' | 'missing_credentials' | 'credentials_present'

export interface AssistantIntegration {
  state: AssistantIntegrationState
  /** Falso enquanto não existir transporte de WhatsApp. */
  channel_active: boolean
}

/** `data` de GET/PUT /clinic/assistant. Sem chave de API. */
export interface AssistantSettings {
  provider: 'simulator' | 'claude' | 'gemini'
  model: string
  integration: AssistantIntegration
}

// users

/** `data` de GET/POST/PUT /users (equipe, só admin). */
export interface TeamMember {
  id: string
  name: string
  email: string
  role: Role
  cro: string | null
  active: boolean
}

/** Corpo de PUT /users/{id}. */
export type TeamMemberInput = Pick<TeamMember, 'name' | 'email' | 'role' | 'cro'>

/** Corpo de POST /users: a senha inicial só existe no cadastro. */
export type TeamMemberCreateInput = TeamMemberInput & { password: string }

/** `data` de GET /professionals: dentistas ativos, para a agenda (todos os papéis). */
export interface Professional {
  id: string
  name: string
  cro: string | null
}

// rooms

/** `data` de GET/POST/PUT /rooms. */
export interface Room {
  id: string
  name: string
  /** `#rrggbb` */
  color: string
  position: number
  created_at: string
  updated_at: string
}

/** Corpo de POST /rooms (sem posição, vai para o fim) e PUT /rooms/{id}. */
export interface RoomInput {
  name: string
  color: string
  position?: number
}

// catalog

/** `data` de GET/POST/PUT /procedure-categories. */
export interface ProcedureCategory {
  id: string
  name: string
  position: number
  created_at: string
  updated_at: string
}

/** Corpo de POST /procedure-categories (sem posição, vai para o fim) e PUT /{id}. */
export interface ProcedureCategoryInput {
  name: string
  position?: number
}

/** `data` de GET/POST/PUT /procedures. */
export interface Procedure {
  id: string
  category_id: string
  code: string | null
  name: string
  description: string | null
  price_cents: number
  duration_minutes: number
  created_at: string
  updated_at: string
}

/** Corpo de POST /procedures e PUT /procedures/{id}. */
export interface ProcedureInput {
  category_id: string
  code: string | null
  name: string
  description: string | null
  price_cents: number | null
  duration_minutes: number | null
}

// clinic hours

/**
 * Faixa de funcionamento em GET/PUT /clinic/hours. `weekday` 0 = domingo;
 * horários `HH:MM` de parede no fuso da clínica.
 */
export interface ClinicHour {
  weekday: number
  opens_at: string
  closes_at: string
}

// appointments

export type AppointmentStatus
  = | 'scheduled'
    | 'confirmed'
    | 'checked_in'
    | 'in_treatment'
    | 'completed'
    | 'cancelled'
    | 'no_show'

/** `data` de GET/POST/PUT /appointments. Instantes em RFC 3339 UTC. */
export interface Appointment {
  id: string
  patient_id: string
  patient_name: string
  dentist_id: string
  dentist_name: string
  room_id: string
  room_name: string
  starts_at: string
  ends_at: string
  status: AppointmentStatus
  status_changed_at: string
  reason: string | null
  cancellation_reason: string | null
  /** Plano a que a consulta de manutenção pertence. */
  treatment_plan_id: string | null
  maintenance: boolean
  /** A consulta tem termo de atendimento assinado vigente. */
  signed: boolean
  /** Termo vigente (abre o PDF por GET /documents/{id}/download); null sem assinatura. */
  signature_document_id: string | null
  created_at: string
  updated_at: string
}

/** Assinatura do termo de atendimento enviada na conclusão: PNG em base64 (sem prefixo `data:`). */
export interface VisitSignature {
  guidance: string
  image: string
  /** "Li e concordo" marcado na tela; a API recusa a assinatura sem ele. */
  consent: true
}

/** Corpo de PUT /appointments/{id} (mover ou redimensionar). */
export interface AppointmentSchedule {
  dentist_id: string
  room_id: string
  starts_at: string
  ends_at: string
  reason: string | null
}

/** Corpo de POST /appointments. */
export interface AppointmentInput extends AppointmentSchedule {
  patient_id: string
}

// visit notes

/** `data` de GET/PUT /appointments/{id}/note e itens de GET /patients/{id}/notes. */
export interface VisitNote {
  id: string
  appointment_id: string
  patient_id: string
  appointment_starts_at: string
  author_id: string
  /** null se o autor não é mais da clínica. */
  author_name: string | null
  body: string
  created_at: string
  updated_at: string
}

// odontogram

export type OdontogramKind
  = | 'cavity' | 'restoration' | 'sealant'
    | 'absent' | 'implant' | 'crown' | 'extraction_indicated'
    | 'bracket' | 'band'
export type OdontogramStatus = 'existing' | 'planned'
export type OdontogramSurface = 'mesial' | 'distal' | 'occlusal' | 'buccal' | 'lingual'

/** Marcação atual (`/patients/{id}/odontogram`). `surface` null: dente inteiro. */
export interface OdontogramMark {
  id: string
  /** Número FDI (11–48 permanentes, 51–85 decíduos). */
  tooth: number
  surface: OdontogramSurface | null
  kind: OdontogramKind
  status: OdontogramStatus
  created_at: string
  updated_at: string
}

/** Corpo de PUT /patients/{id}/odontogram/marks. */
export interface OdontogramMarkInput {
  tooth: number
  surface: OdontogramSurface | null
  kind: OdontogramKind
  status: OdontogramStatus
  appointment_id?: string | null
}

/** Linha da linha do tempo do dente; from/to null: "sem a marcação". */
export interface OdontogramEvent {
  id: string
  tooth: number
  surface: OdontogramSurface | null
  kind: OdontogramKind
  from_status: OdontogramStatus | null
  to_status: OdontogramStatus | null
  appointment_id: string | null
  created_by: string
  /** null se o autor não é mais da clínica. */
  author_name: string | null
  created_at: string
}

// quotes

export type QuoteStatus = 'draft' | 'presented' | 'accepted' | 'rejected'

/** Ação de estado de POST /quotes/{id}/{action}. */
export type QuoteAction = 'present' | 'accept' | 'reject' | 'reopen'

/** `data` de GET/POST/PUT /quotes. `items` só vem no detalhe (a lista os omite). */
export interface Quote {
  id: string
  number: number
  patient_id: string
  patient_name: string
  dentist_id: string
  /** null se o dentista não é mais da clínica. */
  dentist_name: string | null
  /** Plano de tratamento de onde o orçamento foi gerado; null se foi criado à mão. */
  plan_id: string | null
  status: QuoteStatus
  subtotal_cents: number
  discount_cents: number
  total_cents: number
  /** `YYYY-MM-DD` */
  valid_until: string | null
  notes: string | null
  presented_at: string | null
  decided_at: string | null
  rejection_reason: string | null
  created_at: string
  updated_at: string
  items?: QuoteItem[]
}

export interface QuoteItem {
  id: string
  procedure_id: string
  plan_item_id: string | null
  /** Linha que só informa (manutenção por visita): não entra no total. */
  informational: boolean
  description: string
  /** Dente na notação FDI (`16`, `54`). */
  tooth: string | null
  quantity: number
  unit_price_cents: number
  discount_cents: number
  total_cents: number
  position: number
}

/** Corpo de POST /quotes e PUT /quotes/{id}. Totais e preços são da API. */
export interface QuoteInput {
  patient_id: string
  dentist_id: string
  valid_until: string | null
  notes: string | null
  discount_cents: number
  items: QuoteItemInput[]
}

export interface QuoteItemInput {
  procedure_id: string
  description: string | null
  tooth: string | null
  quantity: number
  discount_cents: number
}

// payments

export type PaymentKind = 'payment' | 'refund'

export type PaymentMethod = 'pix' | 'cash' | 'debit_card' | 'credit_card' | 'boleto' | 'bank_transfer'

/** Lançamento do livro: pagamento ou estorno (`refund_of_id` e `reason` só no estorno). */
export interface Payment {
  id: string
  patient_id: string
  /** Exatamente um de `quote_id` e `visit_charge_id` vem preenchido. */
  quote_id: string | null
  visit_charge_id: string | null
  kind: PaymentKind
  method: PaymentMethod
  /** Só no crédito. */
  installments: number | null
  amount_cents: number
  /** `YYYY-MM-DD` */
  paid_at: string
  refund_of_id: string | null
  reason: string | null
  created_by: string
  created_at: string
}

/** `data` de GET /quotes/{id}/balance. devido = total − pago + estornado. */
export interface Balance {
  total_cents: number
  paid_cents: number
  refunded_cents: number
  due_cents: number
}

export interface QuoteBalance extends Balance {
  quote_id: string
  number: number
}

/** `data` de GET /patients/{id}/statement. */
export interface Statement {
  payments: Payment[]
  quotes: QuoteBalance[]
  visit_charges: VisitCharge[]
}

/** Corpo de POST /payments: `quote_id` ou `visit_charge_id`, nunca os dois. */
export interface PaymentInput {
  quote_id?: string
  visit_charge_id?: string
  method: PaymentMethod
  installments: number | null
  amount_cents: number
  paid_at: string
}

/** Corpo de POST /payments/{id}/refund. */
export interface RefundInput {
  amount_cents: number
  reason: string
}

// visit charges

export type VisitChargeStatus = 'open' | 'paid' | 'courtesy' | 'cancelled'

/** `maintenance`: sessão de manutenção de um plano; `procedure`: procedimento de consulta avulsa. */
export type VisitChargeKind = 'maintenance' | 'procedure'

/** Cobrança de uma visita (manutenção ou consulta avulsa); `due_cents` é o que falta receber (0 na cortesia e na cancelada). */
export interface VisitCharge {
  id: string
  patient_id: string
  patient_name: string
  kind: VisitChargeKind
  /** Só na manutenção. */
  plan_id: string | null
  item_id: string | null
  procedure_id: string
  procedure_name: string
  session_id: string | null
  appointment_id: string
  /** Preço do catálogo (ou da manutenção) no dia da cobrança, congelado. */
  amount_cents: number
  discount_cents: number
  discount_reason: string | null
  /** `YYYY-MM-DD` */
  charge_date: string
  status: VisitChargeStatus
  paid_cents: number
  refunded_cents: number
  due_cents: number
  cancelled_at: string | null
  cancel_reason: string | null
  created_at: string
}

/** Linha de GET /visit-charges/preview: o que concluir a consulta cobraria. `covered` vazio = a cobrar. */
export interface VisitChargePreviewItem {
  procedure_id: string
  procedure_name: string
  quantity: number
  covered: 'plan' | 'quote' | ''
  quote_id: string | null
  quote_number: number | null
  amount_cents: number
}

/** Corpo de POST /visit-charges/{id}/discount. */
export interface VisitChargeDiscountInput {
  discount_cents: number
  reason: string
}

// treatment plans

export type PlanStatus = 'draft' | 'pending' | 'active' | 'completed' | 'closed'
export type PlanKind = 'general' | 'orthodontics'
export type PlanCloseReason = 'refused' | 'expired' | 'cancelled' | 'abandoned'
export type PlanItemType = 'fixed' | 'maintenance'

/** Ação de estado de POST /treatment-plans/{id}/{action}. */
export type PlanAction = 'confirm' | 'complete' | 'close' | 'reopen'

/** `data` de GET/POST/PUT /treatment-plans. `items` só vem no detalhe. */
export interface TreatmentPlan {
  id: string
  number: number
  patient_id: string
  patient_name: string
  dentist_id: string
  /** null se o dentista não é mais da clínica. */
  dentist_name: string | null
  title: string
  kind: PlanKind
  notes: string | null
  status: PlanStatus
  /** Só em plano encerrado. */
  close_reason: PlanCloseReason | null
  created_at: string
  updated_at: string
  /** Dias até a próxima manutenção sugerida (1 a 365). */
  maintenance_interval_days: number
  /** A manutenção marcada (só no detalhe do plano); null = sem próxima. */
  next_maintenance: PlanMaintenance | null
  items?: PlanItem[]
}

/** Consulta de manutenção marcada para o plano. */
export interface PlanMaintenance {
  id: string
  starts_at: string
  ends_at: string
  status: AppointmentStatus
  dentist_id: string
  dentist_name: string
  room_id: string
  room_name: string
}

/** Bloco "Próxima manutenção" do modal de conclusão. */
export interface NextMaintenanceSuggestion {
  plan_id: string
  plan_number: number
  plan_title: string
  interval_days: number
  /** Já marcada: nada é sugerido. */
  existing: PlanMaintenance | null
  /** Horário sugerido (sem id), com o dentista e a sala da consulta. */
  suggested: PlanMaintenance | null
}

/** A manutenção escolhida no modal de conclusão (`next_maintenance` do status). */
export interface NextMaintenanceChoice {
  plan_id: string
  starts_at: string
  ends_at: string
}

/** Corpo de POST /treatment-plans/{id}/next-maintenance. */
export interface MaintenanceInput {
  dentist_id: string
  room_id: string
  starts_at: string
  ends_at: string
}

/** Linha de "Planos sem próxima manutenção". */
export interface PendingMaintenancePlan {
  plan_id: string
  plan_number: number
  title: string
  patient_id: string
  patient_name: string
  dentist_id: string
  dentist_name: string | null
  interval_days: number
  /** Início da última consulta concluída do plano; null = nenhuma ainda. */
  last_visit_at: string | null
}

/** Item do plano. Os campos do outro tipo vêm `null`. */
export interface PlanItem {
  id: string
  procedure_id: string
  /** null = o dentista do plano. */
  dentist_id: string | null
  item_type: PlanItemType
  description: string
  /** Dente na notação FDI. */
  tooth: string | null
  position: number
  done: boolean
  // item fixo
  sessions: number | null
  unit_price_cents: number | null
  discount_cents: number | null
  total_cents: number | null
  // manutenção
  interval_days: number | null
  /** Preço vigente hoje. */
  current_price_cents: number | null
  /** Histórico, do início mais antigo ao mais novo. */
  prices?: PlanPrice[]
  // progresso
  sessions_done: number
  last_session_at: string | null
}

export interface PlanPrice {
  id: string
  price_cents: number
  /** `YYYY-MM-DD` */
  starts_on: string
}

/** Corpo de POST /treatment-plans (com `items`) e PUT /treatment-plans/{id}. */
export interface PlanInput {
  patient_id: string
  dentist_id: string
  title: string
  kind: PlanKind
  notes: string | null
  maintenance_interval_days: number
  items?: PlanItemInput[]
}

/** Corpo de POST /treatment-plans/{id}/items e do PUT do item. */
export interface PlanItemInput {
  procedure_id: string
  dentist_id: string | null
  item_type: PlanItemType
  description: string | null
  tooth: string | null
  /** Só item fixo. */
  sessions: number
  /** Só item fixo. */
  discount_cents: number
  /** Só manutenção. */
  interval_days: number
}

/** `data` de POST /treatment-plans/{id}/sessions. */
export interface PlanSession {
  id: string
  item_id: string
  appointment_id: string
  performed_by: string
  performed_at: string
}

// --- Estoque -----------------------------------------------------------

export type MaterialUnit = 'un' | 'box' | 'ml' | 'g' | 'pair'

/** `data` de GET /materials. `balance` é a soma das movimentações e pode ser negativo. */
export interface Material {
  id: string
  name: string
  unit: MaterialUnit
  min_stock: number
  active: boolean
  balance: number
  /** Ativo e com saldo no mínimo ou abaixo dele. */
  below_min: boolean
  created_at: string
  updated_at: string
}

/** Corpo de POST /materials e PUT /materials/{id}. */
export interface MaterialInput {
  name: string
  unit: MaterialUnit
  min_stock: number
  active: boolean
}

export type StockMovementKind = 'purchase' | 'consumption' | 'consumption_reversal' | 'adjustment'

/** Linha do histórico: quantidade com sinal (entrada positiva, baixa negativa). */
export interface StockMovement {
  id: string
  material_id: string
  kind: StockMovementKind
  quantity: number
  unit_cost_cents: number | null
  reason: string | null
  appointment_id: string | null
  created_by: string
  created_at: string
}

/** Material com quantidade: item da ficha técnica ou da baixa da consulta. */
export interface MaterialUsage {
  material_id: string
  material_name: string
  unit: MaterialUnit
  quantity: number
}

/** `data` de GET /appointments/{id}/procedures. */
export interface PerformedProcedure {
  id: string
  procedure_id: string
  procedure_name: string
  plan_item_id: string | null
  quantity: number
  created_by: string
  created_at: string
}

// reports

/** Recebido, estornado e líquido em centavos. */
export interface ReportTotals {
  received_cents: number
  refunded_cents: number
  net_cents: number
}

export interface MethodTotals extends ReportTotals {
  method: PaymentMethod
}

export interface DayTotals extends ReportTotals {
  /** `YYYY-MM-DD` */
  date: string
  by_method: MethodTotals[]
}

/** `data` de GET /reports/received?from=&to= (admin). */
export interface ReceivedReport extends ReportTotals {
  from: string
  to: string
  by_method: MethodTotals[]
  days: DayTotals[]
}

/** Receita líquida de um mês (`data.months[]` de GET /reports/revenue-by-month). */
export interface RevenueMonth extends ReportTotals {
  /** `YYYY-MM` */
  month: string
  /** Mês em andamento: só até hoje. */
  partial: boolean
}

/** `data` de GET /reports/revenue-by-month?months= (admin): do mês mais antigo ao atual. */
export interface RevenueByMonth {
  /** Último dia contado (hoje), `YYYY-MM-DD` */
  through: string
  months: RevenueMonth[]
  /** Mês anterior do dia 1 até o mesmo dia do mês atual: base da variação do mês em andamento. */
  comparison: {
    /** `YYYY-MM` */
    month: string
    through_day: number
    net_cents: number
  }
}

// occupancy

export interface OccupancyWeek {
  /** Segunda-feira, `YYYY-MM-DD` */
  start: string
  /** Minutos de funcionamento × salas */
  capacity_minutes: number
  /** Minutos com consulta não cancelada dentro do horário */
  booked_minutes: number
  /** Semana em andamento: só até hoje. */
  partial: boolean
}

export interface OccupancyRoom {
  id: string
  name: string
  capacity_minutes: number
  booked_minutes: number
}

/** `data` de GET /occupancy?weeks= (todos os papéis): da semana mais antiga à atual. */
export interface Occupancy {
  /** Último dia contado (hoje), `YYYY-MM-DD` */
  through: string
  weeks: OccupancyWeek[]
  /** Por sala, somando toda a janela. */
  rooms: OccupancyRoom[]
}

/** Ocupação de um dia da semana e hora, somando as semanas da janela e todas as salas. */
export interface HeatmapCell {
  /** 0 = domingo, como em /clinic/hours */
  weekday: number
  /** Hora cheia local, 0–23 */
  hour: number
  capacity_minutes: number
  booked_minutes: number
}

/** `data` de GET /occupancy/heatmap?weeks= (todos os papéis): só as células com funcionamento. */
export interface OccupancyHeatmap {
  /** Primeiro e último dia contados, `YYYY-MM-DD` (semanas inteiras anteriores à atual). */
  from: string
  to: string
  weeks: number
  cells: HeatmapCell[]
}

// patient documents

export type DocumentCategory = 'clinical' | 'administrative' | 'visit_term' | 'issued'

/** Documento do paciente (`/patients/{id}/documents`). */
export interface PatientDocument {
  id: string
  patient_id: string
  category: DocumentCategory
  name: string
  content_type: string
  size_bytes: number
  status: 'pending' | 'available'
  uploaded_by: string
  /** Vazio no POST de envio; vem preenchido na lista e na confirmação. */
  uploaded_by_name: string
  created_at: string
  /** Só no termo de atendimento (`visit_term`): a consulta, o horário dela e o hash SHA-256 do conteúdo. */
  appointment_id: string | null
  appointment_starts_at: string | null
  content_sha256: string | null
  /** Quando a consulta do termo foi reaberta; null no termo vigente. */
  reopened_at: string | null
}

/** `data` do POST: o documento e a URL pré-assinada para enviar o arquivo com PUT. */
export interface DocumentUpload extends PatientDocument {
  upload_url: string
  expires_at: string
}

/** `data` de GET /documents/{id}/download. */
export interface DocumentDownload {
  url: string
  expires_at: string
}

// clinical documents (receituário)

/** Item do receituário: concentração em `dosage`, posologia em `instructions`. */
export interface PrescriptionItem {
  medication: string
  dosage: string
  quantity: string
  instructions: string
}

/** Corpo de POST /patients/{id}/prescriptions. `dentist_id` só o admin informa. */
export interface PrescriptionInput {
  dentist_id?: string
  appointment_id?: string
  items: PrescriptionItem[]
  notes: string
}

/** `data` do POST: o receituário emitido; `document_id` é o PDF no histórico do paciente. */
export interface Prescription {
  id: string
  patient_id: string
  document_id: string
  kind: 'prescription'
  subtype: 'simple'
  appointment_id: string | null
  dentist_id: string
  dentist_name: string
  dentist_cro: string
  items: PrescriptionItem[]
  notes: string
  issued_at: string
}
