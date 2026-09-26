// Toda página exige login, salvo as marcadas com definePageMeta({ public: true }).
export default defineNuxtRouteMiddleware(async (to) => {
  const auth = useAuth()
  await auth.init()

  if (auth.isAuthenticated.value) {
    if (to.path === '/login') return navigateTo('/')
    return
  }
  if (to.meta.public) return

  return navigateTo({
    path: '/login',
    query: to.fullPath === '/' ? {} : { redirect: to.fullPath }
  })
})
