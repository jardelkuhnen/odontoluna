<script setup lang="ts">
/** /reports — gráficos de receita por mês e ocupação da agenda (JBK-136). Só admin (AGENTS.md §7). */
import { CHART_WEEKS, useChartData } from '~/composables/useChartData'
import { heatmapTable, revenueTable, roomsTable, toHeatGrid, weeksTable } from '~/utils/charts'

definePageMeta({ roles: ['admin'] })

useSeoMeta({ title: 'Relatórios · OdontoLuna' })

const period = ref('12')
const occView = ref('week')
const showTable = ref(false)

const count = computed(() => Number(period.value))
const {
  revenue, occupancy, heatmap, months, weeks,
  revenueState, occupancyState, heatmapState, revenueError, occupancyError, heatmapError, load
} = useChartData({ revenue: true, heatmap: true, months: count })

onMounted(load)

const revenueTableData = computed(() => revenue.value ? revenueTable(months.value, revenue.value, count.value) : null)
const occupancyTableData = computed(() => {
  if (!occupancy.value) return null
  return occView.value === 'room' ? roomsTable(occupancy.value.rooms, CHART_WEEKS) : weeksTable(weeks.value)
})

const heatmapTableData = computed(() => {
  const grid = heatmap.value && toHeatGrid(heatmap.value)
  return grid && heatmap.value ? heatmapTable(grid, heatmap.value.weeks) : null
})

/** Estado e erro da aba de ocupação escolhida: "por horário" lê outra rota. */
const occState = computed(() => occView.value === 'hour' ? heatmapState.value : occupancyState.value)
const occError = computed(() => occView.value === 'hour' ? heatmapError.value : occupancyError.value)

const tableAvailable = computed(() => revenueState.value === 'data' || occState.value === 'data')
</script>

<template>
  <div>
    <PageHeader
      title="Relatórios"
      subtitle="Receita por mês e ocupação da agenda."
    />

    <div class="flex flex-wrap items-center gap-2 mb-6">
      <UButton
        :icon="showTable ? 'i-lucide-chart-column' : 'i-lucide-table'"
        :disabled="!tableAvailable"
        :aria-pressed="showTable"
        data-testid="toggle-table"
        @click="showTable = !showTable"
      >
        {{ showTable ? 'Ver gráficos' : 'Ver como tabela' }}
      </UButton>
      <UButton
        to="/reports/received"
        icon="i-lucide-wallet"
      >
        Recebimentos
      </UButton>
    </div>

    <div class="space-y-6">
      <SectionCard
        icon="i-lucide-wallet"
        title="Receita por mês"
        data-testid="revenue-card"
      >
        <template #subtitle>
          Pagamentos recebidos menos estornos, por data de recebimento
        </template>
        <SegmentedControl
          v-model="period"
          class="mb-5"
          :options="[{ value: '6', label: '6 meses' }, { value: '12', label: '12 meses' }]"
        />
        <ChartState
          :state="revenueState"
          :height="180"
          empty-title="Nenhum recebimento no período"
          empty-description="Quando houver pagamentos, a receita de cada mês aparece aqui."
          :error-message="revenueError ?? undefined"
          @retry="load"
        >
          <template v-if="revenue && revenueTableData">
            <ChartDataTable
              :table="revenueTableData"
              :visible="showTable"
            />
            <RevenueColumns
              v-show="!showTable"
              :revenue="revenue"
              :count="count"
            />
          </template>
        </ChartState>
      </SectionCard>

      <SectionCard
        icon="i-lucide-calendar-check"
        title="Ocupação da agenda"
        data-testid="occupancy-card"
      >
        <template #subtitle>
          Horas com consulta não cancelada ÷ horas de funcionamento das salas
        </template>
        <SegmentedControl
          v-model="occView"
          class="mb-5"
          :options="[
            { value: 'week', label: 'Por semana' },
            { value: 'room', label: 'Por sala' },
            { value: 'hour', label: 'Por horário', icon: 'i-lucide-grid-3x3' }
          ]"
        />
        <ChartState
          :state="occState"
          :height="occView === 'hour' ? 300 : 160"
          empty-title="Agenda sem horários"
          empty-description="Cadastre o horário de funcionamento e as salas para medir a ocupação."
          :error-message="occError ?? undefined"
          @retry="load"
        >
          <template v-if="occView === 'hour'">
            <template v-if="heatmap && heatmapTableData">
              <ChartDataTable
                :table="heatmapTableData"
                :visible="showTable"
              />
              <OccupancyHeatmap
                v-if="!showTable"
                :heatmap="heatmap"
              />
            </template>
          </template>
          <template v-else-if="occupancy && occupancyTableData">
            <ChartDataTable
              :table="occupancyTableData"
              :visible="showTable"
            />
            <template v-if="!showTable">
              <OccupancyBars
                v-if="occView === 'week'"
                :weeks="weeks"
              />
              <div v-else>
                <p class="mb-4 text-caption text-muted">
                  Soma das últimas {{ CHART_WEEKS }} semanas.
                </p>
                <RoomMeters :rooms="occupancy.rooms" />
              </div>
            </template>
          </template>
        </ChartState>
      </SectionCard>
    </div>
  </div>
</template>
