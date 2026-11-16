<script setup lang="ts">
/**
 * Cabeçalho do Financeiro, compartilhado pelas abas: título, ações da aba e
 * o seletor "A receber" / "A pagar". A aba "A pagar" só aparece para o admin
 * (AGENTS.md §7). O selo mostra a quantidade de vencidas e some quando é zero.
 * A página passa a contagem da própria aba (do resumo que já carregou); a da
 * outra aba o cabeçalho busca sozinho, e só se o papel enxerga essa aba.
 */
const props = defineProps<{
  active: 'receivables' | 'payables'
  /** Contas a receber vencidas; a aba "A receber" passa o seu, a outra deixa o cabeçalho buscar. */
  receivablesOverdue?: number
  /** Contas a pagar vencidas; a aba "A pagar" passa o seu, a outra deixa o cabeçalho buscar. */
  payablesOverdue?: number
}>()

const auth = useAuth()
const receivables = useReceivables()
const payables = usePayables()

const tabs = computed(() => financeTabsFor(auth.user.value?.role))

// Só a aba que a página não conhece, e só se o papel a vê (a Recepção não vê "A pagar").
const other = props.active === 'receivables' ? 'payables' : 'receivables'
const { data: otherOverdue } = useAsyncData(
  `finance:overdue:${other}`,
  async () => {
    if (!tabs.value.some(t => t.value === other)) return undefined
    try {
      return (other === 'payables'
        ? await payables.summary(defaultPayableFilter())
        : await receivables.summary(defaultReceivableFilter())).overdue_count
    } catch {
      return undefined // o selo é um complemento: sem ele a página continua útil
    }
  },
  { lazy: true, server: false }
)

const counts = computed(() => ({
  receivables: props.receivablesOverdue ?? (other === 'receivables' ? otherOverdue.value : undefined),
  payables: props.payablesOverdue ?? (other === 'payables' ? otherOverdue.value : undefined)
}))

function badge(count: number | undefined): string | undefined {
  if (!count) return undefined
  return countLabel(count, 'vencida', 'vencidas')
}

const options = computed(() =>
  tabs.value.map(tab => ({
    value: tab.value,
    label: tab.label,
    badge: badge(counts.value[tab.value]),
    badgeColor: 'error' as const
  }))
)

function go(value: string) {
  const tab = tabs.value.find(t => t.value === value)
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
