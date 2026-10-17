import type {
  ApiList, ApiResponse, Role, TeamMember, TeamMemberCreateInput, TeamMemberInput
} from '~/types/api'

export const TEAM_PAGE_SIZE = 20

export const ROLE_LABEL: Record<Role, string> = {
  admin: 'Administrador',
  dentist: 'Dentista',
  reception: 'Recepção'
}

export const ROLE_OPTIONS = (Object.entries(ROLE_LABEL) as [Role, string][])
  .map(([value, label]) => ({ value, label }))

/** Tamanho mínimo da senha inicial (api/internal/users/dto.go). */
export const PASSWORD_MIN = 8

// --- Formulário ---------------------------------------------------------

export interface TeamMemberForm {
  name: string
  email: string
  role: Role
  cro: string
  /** Só no cadastro. */
  password: string
}

export function emptyTeamMemberForm(): TeamMemberForm {
  return { name: '', email: '', role: 'reception', cro: '', password: '' }
}

export function teamMemberToForm(u: TeamMember): TeamMemberForm {
  return { name: u.name, email: u.email, role: u.role, cro: u.cro ?? '', password: '' }
}

/** Corpo de PUT: textos sem espaços nas pontas; CRO vazio vira null. */
export function formToTeamMemberInput(form: TeamMemberForm): TeamMemberInput {
  return {
    name: form.name.trim(),
    email: form.email.trim(),
    role: form.role,
    cro: form.cro.trim() || null
  }
}

/** Corpo de POST: o de PUT mais a senha inicial, sem alteração. */
export function formToTeamMemberCreateInput(form: TeamMemberForm): TeamMemberCreateInput {
  return { ...formToTeamMemberInput(form), password: form.password }
}

/**
 * Erros que dá para apontar antes de enviar, com as mesmas mensagens da API.
 * `creating` exige a senha inicial.
 */
export function teamMemberFormErrors(form: TeamMemberForm, creating: boolean): Record<string, string> {
  const errors: Record<string, string> = {}
  if (!form.name.trim()) errors.name = 'Campo obrigatório'
  if (!form.email.trim()) errors.email = 'Campo obrigatório'
  if (form.role === 'dentist' && !form.cro.trim()) errors.cro = 'Obrigatório para dentista'
  if (creating && form.password.length < PASSWORD_MIN) {
    errors.password = `Mínimo de ${PASSWORD_MIN} caracteres`
  }
  return errors
}

// --- API ----------------------------------------------------------------

/** Equipe da clínica (`/users`). Só admin (AGENTS.md §7). */
export function useUsers() {
  const { get, post, put } = useApi()

  return {
    list: (s: { q: string, page: number }, signal?: AbortSignal) =>
      get<ApiList<TeamMember>>('/users', {
        query: { q: s.q || undefined, page: s.page, page_size: TEAM_PAGE_SIZE },
        signal
      }),
    create: async (input: TeamMemberCreateInput) =>
      (await post<ApiResponse<TeamMember>>('/users', input)).data,
    update: async (id: string, input: TeamMemberInput) =>
      (await put<ApiResponse<TeamMember>>(`/users/${id}`, input)).data,
    activate: async (id: string) => (await post<ApiResponse<TeamMember>>(`/users/${id}/activate`)).data,
    deactivate: async (id: string) => (await post<ApiResponse<TeamMember>>(`/users/${id}/deactivate`)).data
  }
}
