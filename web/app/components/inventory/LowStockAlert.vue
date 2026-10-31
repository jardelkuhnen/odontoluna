<script setup lang="ts">
/**
 * Aviso global de estoque baixo (layout principal): canto superior direito,
 * em todas as telas e para todos os papéis. O X o esconde só até a página
 * recarregar. Confere o estoque ao abrir e a cada poucos minutos; concluir ou
 * reabrir uma consulta também atualiza (useLowStock().refresh).
 */
const { items, visible, refresh, dismiss } = useLowStock()
const auth = useAuth()

let timer: ReturnType<typeof setInterval> | null = null

onMounted(() => {
  if (!auth.isAuthenticated.value) return
  refresh()
  timer = setInterval(refresh, LOW_STOCK_POLL_MS)
})

onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
})
</script>

<template>
  <div
    v-if="visible"
    role="status"
    aria-live="polite"
    class="fixed top-16 right-3 sm:right-4 z-50 w-[calc(100vw-1.5rem)] max-w-sm rounded-token-md border border-l-4 border-subtle border-l-[var(--color-warning-accent)] bg-[var(--color-warning-soft)] p-3 shadow-sm"
    data-testid="low-stock-alert"
  >
    <div class="flex items-start gap-2">
      <UIcon
        name="i-lucide-package-open"
        class="w-[18px] h-[18px] mt-0.5 shrink-0 text-[var(--color-warning-accent)]"
      />
      <p class="flex-1 min-w-0 text-ui text-[var(--color-warning-text)]">
        <span class="font-medium">Estoque baixo:</span>{{ ' ' }}
        <template
          v-for="(m, i) in items"
          :key="m.id"
        >
          <span v-if="i">, </span>
          <NuxtLink
            to="/inventory"
            class="tnum underline-offset-2 hover:underline"
            :class="m.balance < 0 ? 'font-semibold text-[var(--color-danger-text)]' : ''"
            data-testid="low-stock-item"
          >{{ lowStockLabel(m) }}</NuxtLink>
        </template>
      </p>
      <UButton
        variant="ghost"
        color="neutral"
        size="xs"
        icon="i-lucide-x"
        aria-label="Fechar aviso de estoque baixo"
        data-testid="low-stock-dismiss"
        @click="dismiss"
      />
    </div>
  </div>
</template>
