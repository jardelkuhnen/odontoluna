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
  archived_at: string | null
  created_at: string
  updated_at: string
}

/** Corpo de POST e PUT /patients. Documentos e telefones com ou sem máscara. */
export type PatientInput = Pick<Patient,
  'full_name' | 'social_name' | 'cpf' | 'birth_date' | 'sex' | 'phone' | 'whatsapp'
  | 'email' | 'zip_code' | 'street' | 'number' | 'complement' | 'district' | 'city'
  | 'state' | 'notes'>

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

// rooms e users (listas de apoio da agenda)

/** `data` de GET /rooms. */
export interface Room {
  id: string
  name: string
  /** `#RRGGBB` */
  color: string
  position: number
  created_at: string
  updated_at: string
}

/** `data` de GET /professionals: dentistas ativos. */
export interface Professional {
  id: string
  name: string
  cro: string | null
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
  created_at: string
  updated_at: string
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
