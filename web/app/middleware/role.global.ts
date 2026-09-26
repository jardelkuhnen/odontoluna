// Página com definePageMeta({ roles: [...] }) só abre para esses papéis.
// Roda depois do auth.global (ordem alfabética). O backend é quem garante o
// acesso (AGENTS.md §10); aqui só se evita mostrar a tela.
export default defineNuxtRouteMiddleware((to) => {
  const roles = to.meta.roles
  if (!roles?.length) return
  if (!useAuth().hasRole(...roles)) return navigateTo('/')
})
