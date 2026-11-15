<script setup lang="ts">
/**
 * Cabeçalho do Financeiro, compartilhado pelas abas: título, ações da aba e
 * o seletor "A receber" / "A pagar". A aba "A pagar" só aparece para o admin
 * (AGENTS.md §7). O selo mostra a quantidade de vencidas e some quando é zero.
 */
const props = defineProps<{
  active: 'receivables' | 'payables'
  /** Quantidade de contas a receber vencidas; sem valor, a aba não mostra selo. */
  receivablesOverdue?: number
  /** Quantidade de contas a pagar vencidas; sem valor, a aba não mostra selo. */
  payablesOverdue?: number
}>()

const auth = useAuth()

function badge(count: number | undefined): string | undefined {
  if (!count) return undefined
  return countLabel(count, 'vencida', 'vencidas')
}

const options = computed(() =>
  financeTabsFor(auth.user.value?.role).map(tab => ({
    value: tab.value,
    label: tab.label,
    badge: badge(tab.value === 'receivables' ? props.receivablesOverdue : props.payablesOverdue),
    badgeColor: 'error' as const
  }))
)

function go(value: string) {
  const tab = financeTabsFor(auth.user.value?.role).find(t => t.value === value)
  if (tab && tab.value !== props.active) navigateTo(tab.to)
}
</script>

<template>
  <PageHeader
    title="Financeiro"
    subtitle="Contas a receber e a pagar da clínica, organizadas por vencimento."
  >
    <template
      v-if="$slots.actions"
      #actions
    >
      <div class="hidden sm:flex items-center gap-2">
        <slot name="actions" />
      </div>
    </template>
    <template #tabs>
      <div
        v-if="$slots.actions"
        class="sm:hidden flex flex-wrap items-center gap-2 mb-4"
      >
        <slot name="actions" />
      </div>
      <SegmentedControl
        :model-value="active"
        :options="options"
        size="md"
        data-testid="finance-tabs"
        @update:model-value="go"
      />
    </template>
  </PageHeader>
</template>
