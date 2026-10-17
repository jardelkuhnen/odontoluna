import type { ApiResponse, Clinic, Me, Role, Session, User } from '~/types/api'

// Refresh em andamento, compartilhado para que N requisições com token
// vencido façam um só refresh (o backend rotaciona o refresh token e trata
// reuso como vazamento). Só no cliente: no servidor cada requisição é isolada
// e um Promise em useState não serializa no payload do SSR.
let clientRefreshInFlight: Promise<boolean> | null = null

const TOKEN_COOKIE = {
  maxAge: 60 * 60 * 24 * 7, // o refresh token dura 7 dias (AGENTS.md §7)
  sameSite: 'lax' as const,
  secure: !import.meta.dev
}

/**
 * Sessão do usuário (AGENTS.md §7): tokens em cookie para o SSR enxergar a
 * sessão; usuário e clínica em estado. O frontend só esconde o que o papel
 * não pode usar; quem garante o acesso é o backend.
 */
export function useAuth() {
  const accessToken = useCookie<string | null>('access_token', TOKEN_COOKIE)
  const refreshToken = useCookie<string | null>('refresh_token', TOKEN_COOKIE)
  const user = useState<User | null>('auth:user', () => null)
  const clinic = useState<Clinic | null>('auth:clinic', () => null)
  const router = useRouter()

  const request = createApiClient({
    baseURL: useApiBase(),
    fetch: (path, options) => $fetch(path, options),
    getAccessToken: () => accessToken.value,
    refresh,
    onUnauthorized: async () => clearSession()
  })

  const isAuthenticated = computed(() => !!user.value)

  function hasRole(...roles: Role[]): boolean {
    return !!user.value && roles.includes(user.value.role)
  }

  function startSession(session: Session) {
    accessToken.value = session.access_token
    refreshToken.value = session.refresh_token
    user.value = session.user
  }

  function clearSession() {
    accessToken.value = null
    refreshToken.value = null
    user.value = null
    clinic.value = null
  }

  /** Atualiza a clínica da sessão depois de editá-la (useClinic). */
  function setClinic(value: Clinic) {
    clinic.value = value
  }

  async function fetchMe() {
    const me = await request<ApiResponse<Me>>('/me')
    user.value = me.data.user
    clinic.value = me.data.clinic
  }

  async function login(email: string, password: string): Promise<void> {
    const session = await request<ApiResponse<Session>>('/auth/login', {
      method: 'POST',
      body: { email, password },
      auth: false
    })
    startSession(session.data)
    await fetchMe()
  }

  async function refresh(): Promise<boolean> {
    if (!refreshToken.value) return false
    if (import.meta.client && clientRefreshInFlight) return clientRefreshInFlight

    const run = (async () => {
      try {
        const session = await request<ApiResponse<Session>>('/auth/refresh', {
          method: 'POST',
          body: { refresh_token: refreshToken.value },
          auth: false
        })
        startSession(session.data)
        return true
      } catch {
        clearSession()
        return false
      }
    })()

    if (!import.meta.client) return run
    clientRefreshInFlight = run
    try {
      return await run
    } finally {
      clientRefreshInFlight = null
    }
  }

  async function logout(): Promise<void> {
    const token = refreshToken.value
    clearSession()
    if (token) {
      // Revoga no servidor; se falhar, o token expira sozinho.
      await request('/auth/logout', { method: 'POST', body: { refresh_token: token }, auth: false })
        .catch(() => {})
    }
    // No SSR o middleware é quem redireciona.
    if (import.meta.client) await router.push('/login')
  }

  /**
   * Carrega o usuário quando há tokens e ainda não há usuário. Nunca lança:
   * o middleware aguarda isto no SSR. Sessão inválida já foi limpa pelo
   * onUnauthorized; com a API fora do ar os tokens ficam para a próxima vez.
   */
  async function init(): Promise<void> {
    if (user.value || (!accessToken.value && !refreshToken.value)) return
    try {
      await fetchMe()
    } catch {
      // sem usuário, o middleware manda para o login
    }
  }

  return {
    user: readonly(user),
    clinic: readonly(clinic),
    accessToken: readonly(accessToken),
    isAuthenticated,
    hasRole,
    setClinic,
    login,
    logout,
    refresh,
    init
  }
}
