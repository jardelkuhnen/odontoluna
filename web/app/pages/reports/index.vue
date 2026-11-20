<script setup lang="ts">
/** /reports — gráficos de receita por mês e ocupação da agenda (JBK-136). Só admin (AGENTS.md §7). */
import type { Occupancy, RevenueByMonth } from '~/types/api'
import type { ChartStateName } from '~/utils/charts'
import { hasCapacity, hasRevenue, revenueTable, roomsTable, toChartMonths, toChartWeeks, weeksTable } from '~/utils/charts'

definePageMeta({ roles: ['admin'] })

useSeoMeta({ title: 'Relatórios · OdontoLuna' })

/** Meses lidos da API; o seletor de 6 meses só recorta. */
const MONTHS = 12
const WEEKS = 8

const reports = useReports()
const occupancyApi = useOccupancy()

const revenue = ref<RevenueByMonth | null>(null)
const occupancy = ref<Occupancy | null>(null)
const loading = ref(true)
const revenueError = ref<string | null>(null)
const occupancyError = ref<string | null>(null)

const period = ref('12')
const occView = ref('week')
const showTable = ref(false)

function messageOf(e: unknown): string {
  return (e as { message?: string }).message || 'Tente de novo em instantes.'
}

async function load() {
  loading.value = true
  revenueError.value = occupancyError.value = null
  const [rev, occ] = await Promise.allSettled([reports.revenueByMonth(MONTHS), occupancyApi.get(WEEKS)])
  if (rev.status === 'fulfilled') revenue.value = rev.value
  else revenueError.value = messageOf(rev.reason)
  if (occ.status === 'fulfilled') occupancy.value = occ.value
  else occupancyError.value = messageOf(occ.reason)
  loading.value = false
}

onMounted(load)

const count = computed(() => Number(period.value))
const months = computed(() => revenue.value ? toChartMonths(revenue.value) : [])
const weeks = computed(() => occupancy.value ? toChartWeeks(occupancy.value) : [])

const revenueState = computed<ChartStateName>(() => {
  if (loading.value) return 'loading'
  if (revenueError.value || !revenue.value) return 'error'
  return hasRevenue(months.value.slice(-count.value)) ? 'data' : 'empty'
})

const occupancyState = computed<ChartStateName>(() => {
  if (loading.value) return 'loading'
  if (occupancyError.value || !occupancy.value) return 'error'
  return hasCapacity(weeks.value) ? 'data' : 'empty'
})

const revenueTableData = computed(() => revenue.value ? revenueTable(months.value, revenue.value, count.value) : null)
const occupancyTableData = computed(() => {
  if (!occupancy.value) return null
  return occView.value === 'room' ? roomsTable(occupancy.value.rooms, WEEKS) : weeksTable(weeks.value)
})

const tableAvailable = computed(() => revenueState.value === 'data' || occupancyState.value === 'data')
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
          :options="[{ value: 'week', label: 'Por semana' }, { value: 'room', label: 'Por sala' }]"
        />
        <ChartState
          :state="occupancyState"
          :height="160"
          empty-title="Agenda sem horários"
          empty-description="Cadastre o horário de funcionamento e as salas para medir a ocupação."
          :error-message="occupancyError ?? undefined"
          @retry="load"
        >
          <template v-if="occupancy && occupancyTableData">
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
                  Soma das últimas {{ WEEKS }} semanas.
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
