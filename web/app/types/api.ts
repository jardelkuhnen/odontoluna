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
