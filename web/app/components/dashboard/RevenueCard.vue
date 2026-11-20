<script setup lang="ts">
/** Card de receita do Início (JBK-136): receita líquida do mês, variação e sparkline. Só admin (AGENTS.md §7). */
import type { RevenueByMonth } from '~/types/api'
import type { ChartStateName } from '~/utils/charts'
import { monthDelta, monthLong, revenueSparkLabel, revenueTable, toChartMonths } from '~/utils/charts'

interface Props {
  state: ChartStateName
  revenue: RevenueByMonth | null
  errorMessage?: string
}

const props = withDefaults(defineProps<Props>(), { errorMessage: undefined })

defineEmits<{ retry: [] }>()

const months = computed(() => props.revenue ? toChartMonths(props.revenue) : [])
const current = computed(() => months.value.at(-1))
const delta = computed(() => props.revenue ? monthDelta(months.value, months.value.length - 1, props.revenue) : null)

const label = computed(() => {
  if (!current.value) return 'Receita do mês'
  const name = monthLong(current.value.key).split('/')[0]
  return current.value.partial ? `Receita de ${name} (até hoje)` : `Receita de ${name}`
})
</script>

<template>
  <StatCard
    icon="i-lucide-wallet"
    :label="label"
    :state="state"
    empty-title="Sem recebimentos ainda"
    empty-description="Os pagamentos recebidos aparecem aqui."
    :error-message="errorMessage"
    data-testid="revenue-card"
    @retry="$emit('retry')"
  >
    <template v-if="revenue && current && delta">
      <p
        class="text-display text-default tnum"
        data-testid="revenue-value"
      >
        <Money :cents="current.netCents" />
      </p>
      <div class="mt-1 flex flex-wrap items-center gap-2">
        <ChartDelta :value="delta.value" />
        <span class="text-caption text-muted">vs. {{ delta.base }}</span>
      </div>
      <div class="mt-4">
        <Sparkline
          :values="months.map(m => m.netCents)"
          :label="revenueSparkLabel(months)"
        />
        <div
          class="mt-1 flex justify-between text-caption text-subtle"
          aria-hidden="true"
        >
          <span>{{ months[0]!.short }}</span><span>{{ current.short }}</span>
        </div>
      </div>
      <ChartDataTable
        :table="revenueTable(months, revenue)"
        :visible="false"
      />
      <NuxtLink
        to="/reports"
        class="mt-3 inline-flex items-center gap-1 text-ui text-[var(--color-primary-soft-text)] rounded-token-xs focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--color-primary)]"
      >
        Ver em Relatórios
        <UIcon
          name="i-lucide-arrow-right"
          class="w-4 h-4"
        />
      </NuxtLink>
    </template>
  </StatCard>
</template>
