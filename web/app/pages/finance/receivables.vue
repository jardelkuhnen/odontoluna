<script setup lang="ts">
/**
 * /finance/receivables — o que os pacientes devem, por vencimento: parcelas de
 * orçamento aceito, saldo de orçamento sem parcelas e cobranças de visita.
 * "Recebidas" e "Recebido em <mês>" contam pelo dia do pagamento, não pelo vencimento.
 * Admin e recepção (AGENTS.md §7); receber abre o modal "Registrar recebimento".
 */
import type { Receivable } from '~/types/receivables'
import type { ReceiveSummary } from '~/utils/receivables'

definePageMeta({ roles: ['admin', 'reception'] })

useSeoMeta({ title: 'A receber · Financeiro · OdontoLuna' })

const receivables = useReceivables()
const appointments = useAppointments()

const filter = reactive(defaultReceivableFilter())
const page = ref(1)
const search = ref('')

const { data, status, error, refresh } = await useAsyncData(
  'finance:receivables',
  async () => {
    const [list, summary] = await Promise.all([receivables.list(filter, page.value), receivables.summary(filter)])
    return { list, summary }
  },
  { watch: [() => filter.status, () => filter.due, () => filter.dentist_id, () => filter.q, page] }
)

// Os dentistas só alimentam o seletor; sem eles a lista continua usável.
const { data: professionals } = useAsyncData(
  'finance:professionals',
  () => appointments.professionals().catch(() => []),
  { lazy: true, server: false, default: () => [] }
)

// Filtro novo volta para a primeira página.
watch(() => [filter.status, filter.due, filter.dentist_id, filter.q], () => {
  page.value = 1
})

const items = computed(() => data.value?.list.data ?? [])
const summary = computed(() => data.value?.summary)
const total = computed(() => data.value?.list.meta.total ?? 0)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / RECEIVABLE_PAGE_SIZE)))
const isLoading = computed(() => status.value === 'pending' && !data.value)

const today = todayInSaoPaulo(new Date())
const monthLabel = monthName(today)

const groups = computed(() => summary.value ? groupReceivables(items.value, summary.value.groups) : [])
const footer = computed(() => summary.value ? receivablesFooter(filter.status, summary.value.groups, today) : null)
const aging = computed(() => summary.value ? agingRows(summary.value.aging) : [])

// --- Filtros --------------------------------------------------------------

const dentistItems = computed(() => [
  { value: 'all', label: 'Dentista: todos' },
  ...(professionals.value ?? []).map(p => ({ value: p.id, label: `Dentista: ${p.name}` }))
])
const dentistModel = computed({
  get: () => filter.dentist_id || 'all',
  set: (v: string) => {
    filter.dentist_id = v === 'all' ? '' : v
  }
})

// --- Receber ---------------------------------------------------------------

const receiving = ref<ReceiveSummary | null>(null)
const receiveOpen = ref(false)

function openReceive(r: Receivable) {
  receiving.value = receiveSummaryOf(r)
  receiveOpen.value = true
}

/** Lista e indicadores mudam juntos; se a página esvaziou, volta uma. */
async function onReceived() {
  await refresh()
  if (!items.value.length && page.value > 1) page.value -= 1
}
</script>

<template>
  <div>
    <FinanceHeader
      active="receivables"
      :receivables-overdue="summary?.overdue_count"
    >
      <template #actions>
        <FinanceExportButton
          :fetch-csv="() => receivables.exportCsv(filter)"
          :filename="receivablesCsvName(today)"
          error-text="Não foi possível exportar as contas."
          data-testid="receivables-export"
        />
      </template>
    </FinanceHeader>

    <UAlert
      v-if="error"
      color="error"
      variant="soft"
      title="Erro"
      description="Não foi possível carregar as contas a receber."
      class="mb-4"
    />

    <!-- Indicadores: não mudam com os filtros -->
    <dl
      v-if="summary"
      class="grid grid-cols-2 lg:grid-cols-4 gap-3 mb-6"
      data-testid="receivables-indicators"
    >
      <FinanceIndicator
        label="Vencido"
        dot="danger"
        danger
        :value="formatMoney(summary.overdue_cents)"
        :hint="indicatorHint(summary.overdue_count, summary.overdue_patients)"
      />
      <FinanceIndicator
        label="Vence hoje"
        dot="warning"
        :value="formatMoney(summary.due_today_cents)"
        :hint="indicatorHint(summary.due_today_count)"
      />
      <FinanceIndicator
        label="Próximos 7 dias"
        :value="formatMoney(summary.next_7_days_cents)"
        :hint="indicatorHint(summary.next_7_days_count)"
      />
      <FinanceIndicator
        :label="`Recebido em ${monthLabel}`"
        :value="formatMoney(summary.received_month_cents)"
        :hint="`${summary.received_percent}% dos ${formatMoney(summary.planned_month_cents)} previstos`"
        :progress="progressWidth(summary.received_percent)"
      />
    </dl>

    <!-- Filtros -->
    <div class="flex flex-wrap items-center gap-2 mb-4">
      <SearchBar
        v-model="search"
        class="w-full sm:w-72"
        max-width="max-w-none"
        placeholder="Buscar paciente ou orçamento"
        data-testid="receivables-search"
        @update:debounced="filter.q = $event.trim()"
      />
      <SegmentedControl
        v-model="filter.status"
        :options="RECEIVABLE_STATUS_OPTIONS"
        data-testid="receivables-status"
      />
      <div class="hidden md:block flex-1" />
      <USelect
        v-model="filter.due"
        :items="FINANCE_DUE_ITEMS"
        value-key="value"
        class="w-full sm:w-auto sm:min-w-56"
        aria-label="Filtrar por vencimento"
        data-testid="receivables-due"
      />
      <USelect
        v-model="dentistModel"
        :items="dentistItems"
        value-key="value"
        class="w-full sm:w-auto sm:min-w-48"
        aria-label="Filtrar por dentista"
        data-testid="receivables-dentist"
      />
    </div>

    <div class="flex flex-wrap items-start gap-6">
      <FinanceList
        v-model:page="page"
        :groups="groups"
        :columns="[
          { label: 'Vencimento' }, { label: 'Paciente e origem' }, { label: 'Forma' },
          { label: 'Valor', right: true }, { label: 'Situação' }, { label: 'Ação', right: true }
        ]"
        grid-class="grid-cols-[88px_minmax(0,1fr)_124px_100px_140px_84px]"
        min-width-class="min-w-[800px]"
        :row-key="receivableKey"
        :loading="isLoading"
        :pending="status === 'pending'"
        empty-description="Ajuste os filtros para ver outras contas."
        :noun="['parcela', 'parcelas']"
        :footer="footer"
        :total-pages="totalPages"
        :total="total"
        :page-size="RECEIVABLE_PAGE_SIZE"
        test-prefix="receivables"
        row-testid="receivable-row"
      >
        <template #row="{ item: r }">
          <span class="tnum">{{ formatDate(r.due_date) }}</span>
          <div class="min-w-0">
            <div class="font-medium text-default">
              {{ r.patient_name }}
            </div>
            <div class="mt-0.5 text-caption text-muted">
              {{ originText(r.kind, r.origin) }}
            </div>
          </div>
          <span class="text-muted">{{ methodText(r) }}</span>
          <span class="text-right">
            <Money
              :cents="displayCents(r)"
              strong
            />
          </span>
          <div>
            <StatusBadge
              :role="installmentStatusRole(r.status)"
              :label="receivableStatusText(r)"
              :dot="r.status === 'overdue'"
            />
          </div>
          <div class="flex justify-end">
            <UButton
              v-if="r.status !== 'paid'"
              size="sm"
              class="bg-[var(--color-primary-soft)] text-[var(--color-primary-soft-text)] hover:bg-[var(--color-primary-soft)]"
              :aria-label="`Receber de ${r.patient_name}: ${originText(r.kind, r.origin)}`"
              data-testid="receivable-receive"
              @click="openReceive(r)"
            >
              Receber
            </UButton>
          </div>
        </template>
      </FinanceList>

      <!-- Painel lateral: atraso por faixa -->
      <UCard
        v-if="summary"
        class="flex-[1_1_16rem] min-w-0"
        data-testid="receivables-aging"
      >
        <h2 class="text-h3 text-default">
          Atraso por faixa
        </h2>
        <p class="mt-0.5 mb-4 text-caption text-muted">
          Parcelas vencidas e ainda não recebidas.
        </p>
        <ul class="flex flex-col gap-3.5">
          <li
            v-for="b in aging"
            :key="b.band"
            :data-testid="`receivables-aging-${b.band}`"
          >
            <div class="flex justify-between gap-2 text-body">
              <span>{{ b.label }}</span>
              <span class="font-semibold tnum">{{ formatMoney(b.totalCents) }}</span>
            </div>
            <div class="text-caption text-muted">
              {{ b.countText }}
            </div>
            <div
              class="mt-1.5 h-1 rounded-full bg-surface-sunken"
              aria-hidden="true"
            >
              <div
                class="h-1 rounded-full"
                :style="{ width: `${b.percent}%`, backgroundColor: roleAccentColor(b.role) }"
              />
            </div>
          </li>
        </ul>
      </UCard>
    </div>

    <ReceivableReceiveModal
      v-if="receiving"
      v-model:open="receiveOpen"
      :summary="receiving"
      @received="onReceived"
    />
  </div>
</template>
