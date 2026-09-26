import type { Role } from '~/types/api'

declare module '#app' {
  interface PageMeta {
    /** Página aberta sem login (middleware/auth.global.ts). */
    public?: boolean
    /** Papéis que podem abrir a página (middleware/role.global.ts). */
    roles?: Role[]
  }
}

export {}
