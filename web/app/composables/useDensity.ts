/**
 * useDensity — global UI density toggle (comfortable | compact).
 *
 * Persists in a cookie so the server can pick the right value during SSR
 * and avoid a comfortable→compact flash for users on compact mode.
 * Applies as a class on <html>.
 * Forced to 'comfortable' on viewports < 1024 px to keep tap targets ≥ 44 px.
 *
 * docs/design-system.md §5
 */

export type Density = 'comfortable' | 'compact'

export function useDensity() {
  const cookie = useCookie<string | undefined>('ui:density', {
    sameSite: 'lax',
    maxAge: 60 * 60 * 24 * 365
  })

  // Cookie ausente ou adulterado cai no padrão.
  const density = useState<Density>('ui:density', () => cookie.value === 'compact' ? 'compact' : 'comfortable')

  // Bind the class to <html> on both server and client so SSR ships the
  // right density and there is no FOUC for compact-mode users.
  useHead({
    htmlAttrs: { class: () => `density-${density.value}` }
  })

  function applyToHtml(value: Density) {
    if (!import.meta.client) return
    const html = document.documentElement
    html.classList.remove('density-comfortable', 'density-compact')
    html.classList.add(`density-${value}`)
  }

  function setDensity(value: Density) {
    density.value = value
    cookie.value = value
    applyToHtml(value)
  }

  function toggle() {
    setDensity(density.value === 'comfortable' ? 'compact' : 'comfortable')
  }

  // Narrow viewports get forced to comfortable so tap targets stay ≥ 44 px.
  // Client-only (called from onMounted): SSR cannot know viewport width, and
  // the cookie still seeds the initial render so desktop users see no flash.
  function init() {
    const narrow = window.matchMedia('(max-width: 1023px)').matches
    density.value = narrow ? 'comfortable' : density.value
    applyToHtml(density.value)
  }

  return {
    density,
    setDensity,
    toggle,
    init
  }
}
