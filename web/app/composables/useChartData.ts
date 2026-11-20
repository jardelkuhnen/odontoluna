import type { Occupancy, RevenueByMonth } from '~/types/api'
import { chartState, errorMessageOf, hasCapacity, hasRevenue, toChartMonths, toChartWeeks } from '~/utils/charts'

/** Meses lidos da API; o seletor de 6 meses só recorta. */
export const CHART_MONTHS = 12
export const CHART_WEEKS = 8

/**
 * Dados e estados dos gráficos de receita (só admin) e ocupação (todos),
 * compartilhados por Relatórios e Início. Cada gráfico falha sozinho.
 * `months` é quantos dos meses lidos aparecem (a receita só é "vazia" se
 * esses meses não tiverem movimento).
 */
export function useChartData(options: { revenue: boolean, months?: Ref<number> }) {
  const reports = useReports()
  const occupancyApi = useOccupancy()

  const revenue = ref<RevenueByMonth | null>(null)
  const occupancy = ref<Occupancy | null>(null)
  const loading = ref(true)
  const revenueError = ref<string | null>(null)
  const occupancyError = ref<string | null>(null)

  async function load() {
    loading.value = true
    revenueError.value = occupancyError.value = null
    const [rev, occ] = await Promise.allSettled([
      options.revenue ? reports.revenueByMonth(CHART_MONTHS) : Promise.resolve(null),
      occupancyApi.get(CHART_WEEKS)
    ])
    if (rev.status === 'fulfilled') revenue.value = rev.value
    else revenueError.value = errorMessageOf(rev.reason)
    if (occ.status === 'fulfilled') occupancy.value = occ.value
    else occupancyError.value = errorMessageOf(occ.reason)
    loading.value = false
  }

  const months = computed(() => revenue.value ? toChartMonths(revenue.value) : [])
  const weeks = computed(() => occupancy.value ? toChartWeeks(occupancy.value) : [])

  const revenueState = computed(() => chartState({
    loading: loading.value,
    failed: revenueError.value !== null,
    present: revenue.value !== null,
    hasData: hasRevenue(months.value.slice(-(options.months?.value ?? CHART_MONTHS)))
  }))
  const occupancyState = computed(() => chartState({
    loading: loading.value,
    failed: occupancyError.value !== null,
    present: occupancy.value !== null,
    hasData: hasCapacity(weeks.value)
  }))

  return { revenue, occupancy, months, weeks, revenueState, occupancyState, revenueError, occupancyError, load }
}
