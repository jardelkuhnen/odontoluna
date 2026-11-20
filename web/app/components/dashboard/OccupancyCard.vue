<script setup lang="ts">
/** Card de ocupação do Início (JBK-136): ocupação da semana, variação em p.p. e sparkline. Todos os papéis. */
import type { Occupancy } from '~/types/api'
import type { ChartStateName } from '~/utils/charts'
import {
  formatMinutes, formatPct, occupancyHeadline, occupancyPct, occupancySparkLabel, toChartWeeks, weekdayName, weeksTable
} from '~/utils/charts'

interface Props {
  state: ChartStateName
  occupancy: Occupancy | null
  errorMessage?: string
}

const props = withDefaults(defineProps<Props>(), { errorMessage: undefined })

defineEmits<{ retry: [] }>()

const weeks = computed(() => props.occupancy ? toChartWeeks(props.occupancy) : [])
const headline = computed(() => occupancyHeadline(weeks.value))
</script>

<template>
  <StatCard
    icon="i-lucide-calendar-check"
    label="Ocupação da agenda (semana atual)"
    :state="state"
    empty-title="Agenda sem horários"
    empty-description="Cadastre o horário de funcionamento e as salas para medir a ocupação."
    :error-message="errorMessage"
    data-testid="occupancy-card"
    @retry="$emit('retry')"
  >
    <template v-if="occupancy && headline">
      <p
        class="text-display text-default tnum"
        data-testid="occupancy-value"
      >
        {{ formatPct(headline.pct) }}
      </p>
      <div class="mt-1 flex flex-wrap items-center gap-2">
        <ChartDelta
          :value="headline.deltaPp"
          unit=" p.p."
        />
        <span class="text-caption text-muted">vs. semana passada</span>
      </div>
      <div class="mt-4">
        <Sparkline
          :values="weeks.map(w => occupancyPct(w.bookedMinutes, w.capacityMinutes))"
          :label="occupancySparkLabel(weeks)"
        />
        <div
          class="mt-1 flex justify-between text-caption text-subtle"
          aria-hidden="true"
        >
          <span>{{ weeks.length }} sem. atrás</span><span>Agora</span>
        </div>
      </div>
      <ChartDataTable
        :table="weeksTable(weeks)"
        :visible="false"
      />
      <p class="mt-3 text-caption text-muted tnum">
        {{ formatMinutes(headline.current.bookedMinutes) }} de {{ formatMinutes(headline.current.capacityMinutes) }} ocupadas<template v-if="headline.current.partial">
          até {{ weekdayName(occupancy.through) }}
        </template>
      </p>
    </template>
  </StatCard>
</template>
