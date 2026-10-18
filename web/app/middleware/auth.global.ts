// Toda página exige login, salvo as marcadas com definePageMeta({ public: true }).

// Páginas só para quem não entrou. /verify-email e /reset-password ficam de
// fora: o link do e-mail precisa funcionar mesmo com alguém logado.
const GUEST_ONLY = ['/login', '/signup', '/forgot-password']

export default defineNuxtRouteMiddleware(async (to) => {
  const auth = useAuth()
  await auth.init()

  if (auth.isAuthenticated.value) {
    if (GUEST_ONLY.includes(to.path)) return navigateTo('/')
    return
  }
  if (to.meta.public) return

  return navigateTo({
    path: '/login',
    query: to.fullPath === '/' ? {} : { redirect: to.fullPath }
  })
})
