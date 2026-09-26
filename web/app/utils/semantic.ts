/**
 * Papéis semânticos de cor (docs/design-system.md §2.4) e seu mapeamento
 * para as cores do Nuxt UI e para os tokens de destaque.
 */
export type SemanticRole
  = | 'primary'
    | 'success'
    | 'info'
    | 'warning'
    | 'danger'
    | 'neutral'

/** Nomes de cor do Nuxt UI, iguais aos aliases de `app.config.ts`. */
export type UiColor
  = | 'primary'
    | 'success'
    | 'info'
    | 'warning'
    | 'error'
    | 'neutral'

/** No Nuxt UI o papel `danger` se chama `error`. */
export function roleToUiColor(role: SemanticRole): UiColor {
  return role === 'danger' ? 'error' : role
}

const ACCENT_TOKEN: Record<SemanticRole, string> = {
  primary: '--color-primary',
  success: '--color-success-accent',
  info: '--color-info-accent',
  warning: '--color-warning-accent',
  danger: '--color-danger-accent',
  neutral: '--color-text-muted'
}

/** Cor saturada do papel, para ícones, pontos e trilhos (nunca fundos). */
export function roleAccentColor(role: SemanticRole): string {
  return `var(${ACCENT_TOKEN[role]})`
}
