<script setup lang="ts">
/**
 * /finance/payables — contas a pagar da clínica por vencimento. Só admin
 * (AGENTS.md §7): a lista mostra a folha de pagamento. Pagar não tem modal:
 * marca como paga hoje, com "Desfazer" no aviso.
 */
import type { Payable, PayableCategory } from '~/types/payables'

definePageMeta({ roles: ['admin'] })

useSeoMeta({ title: 'A pagar · Financeiro · OdontoLuna' })

const payables = usePayables()
const toast = useToast()

const filter = reactive(defaultPayableFilter())
const page = ref(1)
const search = ref('')

const { data, status, error, refresh } = await useAsyncData(
  'finance:payables',
  async () => {
    const [list, summary] = await Promise.all([payables.list(filter, page.value), payables.summary(filter)])
    return { list, summary }
  },
  { watch: [() => filter.status, () => filter.due, () => filter.category, () => filter.q, page] }
)

// Filtro novo volta para a primeira página.
watch(() => [filter.status, filter.due, filter.category, filter.q], () => {
  page.value = 1
})

const items = computed(() => data.value?.list.data ?? [])
const summary = computed(() => data.value?.summary)
const total = computed(() => data.value?.list.meta.total ?? 0)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAYABLE_PAGE_SIZE)))
const isLoading = computed(() => status.value === 'pending' && !data.value)

const groups = computed(() => summary.value ? groupPayables(items.value, summary.value.groups) : [])
const today = todayInSaoPaulo(new Date())
const footer = computed(() => summary.value ? payablesFooter(filter.status, summary.value.groups, today) : null)
const monthLabel = monthName(today)
const paidPercent = computed(() => summary.value
  ? percentOf(summary.value.paid_month_cents, summary.value.planned_month_cents)
  : 0)
const maxCategoryCents = computed(() => summary.value?.by_category[0]?.total_cents ?? 0)

// --- Filtros --------------------------------------------------------------

const categoryItems = [
  { value: 'all', label: 'Categoria: todas' },
  ...PAYABLE_CATEGORY_OPTIONS.map(o => ({ value: o.value, label: `Categoria: ${o.label.toLowerCase()}` }))
]
const categoryModel = computed({
  get: () => filter.category || 'all',
  set: (v: string) => {
    filter.category = v === 'all' ? '' : v as PayableCategory
  }
})

// --- Ações ----------------------------------------------------------------

function notifyError(err: unknown, fallback: string) {
  toast.add({ title: 'Erro', description: friendlyError(err, fallback), color: 'error' })
}

async function undo(p: Payable) {
  try {
    await payables.unpay(p.id)
    toast.add({ title: 'Pagamento desfeito', color: 'neutral' })
    await refresh()
  } catch (err) {
    notifyError(err, 'Não foi possível desfazer o pagamento.')
  }
}

const payingId = ref<string | null>(null)

async function pay(p: Payable) {
  payingId.value = p.id
  try {
    await payables.pay(p.id)
    toast.add({
      title: 'Conta paga',
      description: p.description,
      color: 'success',
      duration: 8000,
      actions: [{ label: 'Desfazer', color: 'neutral', variant: 'outline', onClick: () => undo(p) }]
    })
    await refresh()
  } catch (err) {
    notifyError(err, 'Não foi possível registrar o pagamento.')
  } finally {
    payingId.value = null
  }
}

const newOpen = ref(false)

async function onCreated() {
  page.value = 1
  await refresh()
}
</script>

<template>
  <div>
    <FinanceHeader
      active="payables"
      :payables-overdue="summary?.overdue_count"
    >
      <template #actions>
        <FinanceExportButton
          :fetch-csv="() => payables.exportCsv(filter)"
          :filename="payablesCsvName(today)"
          error-text="Não foi possível exportar as contas."
          data-testid="payables-export"
        />
        <UButton
          icon="i-lucide-plus"
          class="bg-[var(--color-primary-soft)] text-[var(--color-primary-soft-text)] hover:bg-[var(--color-primary-soft)]"
          data-testid="payables-new"
          @click="newOpen = true"
        >
          Nova conta a pagar
        </UButton>
      </template>
    </FinanceHeader>

    <UAlert
      v-if="error"
      color="error"
      variant="soft"
      title="Erro"
      description="Não foi possível carregar as contas a pagar."
      class="mb-4"
    />

    <!-- Indicadores: não mudam com os filtros -->
    <dl
      v-if="summary"
      class="grid grid-cols-2 lg:grid-cols-4 gap-3 mb-6"
      data-testid="payables-indicators"
    >
      <FinanceIndicator
        label="Vencido"
        dot="danger"
        danger
        :value="formatMoney(summary.overdue_cents)"
        :hint="countLabel(summary.overdue_count, 'conta', 'contas')"
      />
      <FinanceIndicator
        label="Vence hoje"
        dot="warning"
        :value="formatMoney(summary.due_today_cents)"
      />
      <FinanceIndicator
        label="Próximos 7 dias"
        :value="formatMoney(summary.next_7_days_cents)"
      />
      <FinanceIndicator
        :label="`Pago em ${monthLabel}`"
        :value="formatMoney(summary.paid_month_cents)"
        :hint="`${paidPercent}% dos ${formatMoney(summary.planned_month_cents)} previstos`"
        :progress="paidPercent"
      />
    </dl>

    <!-- Filtros -->
    <div class="flex flex-wrap items-center gap-2 mb-4">
      <SearchBar
        v-model="search"
        class="w-full sm:w-72"
        max-width="max-w-none"
        placeholder="Buscar fornecedor ou descrição"
        data-testid="payables-search"
        @update:debounced="filter.q = $event.trim()"
      />
      <SegmentedControl
        v-model="filter.status"
        :options="PAYABLE_STATUS_OPTIONS"
        data-testid="payables-status"
      />
      <div class="hidden md:block flex-1" />
      <USelect
        v-model="filter.due"
        :items="FINANCE_DUE_ITEMS"
        value-key="value"
        class="w-full sm:w-auto sm:min-w-56"
        aria-label="Filtrar por vencimento"
        data-testid="payables-due"
      />
      <USelect
        v-model="categoryModel"
        :items="categoryItems"
        value-key="value"
        class="w-full sm:w-auto sm:min-w-48"
        aria-label="Filtrar por categoria"
        data-testid="payables-category"
      />
    </div>

    <div class="flex flex-wrap items-start gap-6">
      <FinanceList
        v-model:page="page"
        :groups="groups"
        :columns="[
          { label: 'Vencimento' }, { label: 'Descrição e fornecedor' }, { label: 'Categoria' },
          { label: 'Valor', right: true }, { label: 'Situação' }, { label: 'Ação', right: true }
        ]"
        grid-class="grid-cols-[88px_minmax(0,1fr)_140px_100px_140px_84px]"
        min-width-class="min-w-[820px]"
        :row-key="(p: Payable) => p.id"
        :loading="isLoading"
        :pending="status === 'pending'"
        empty-description="Ajuste os filtros ou crie uma nova conta a pagar."
        :noun="['conta', 'contas']"
        :footer="footer"
        :total-pages="totalPages"
        :total="total"
        :page-size="PAYABLE_PAGE_SIZE"
        test-prefix="payables"
        row-testid="payable-row"
      >
        <template #row="{ item: p }">
          <span class="tnum">{{ formatDate(p.due_date) }}</span>
          <div class="min-w-0">
            <div class="font-medium text-default">
              {{ p.description }}
            </div>
            <div
              v-if="payableSubtitle(p)"
              class="mt-0.5 text-caption text-muted"
            >
              {{ payableSubtitle(p) }}
            </div>
          </div>
          <span class="text-muted">{{ PAYABLE_CATEGORY_LABEL[p.category] }}</span>
          <span class="text-right">
            <Money
              :cents="p.amount_cents"
              strong
            />
          </span>
          <div>
            <StatusBadge
              :role="payableStatusRole(p.status)"
              :label="payableStatusText(p.status, p.days)"
              :dot="p.status === 'overdue'"
            />
          </div>
          <div class="flex justify-end">
            <UButton
              v-if="p.status !== 'paid'"
              size="sm"
              class="bg-[var(--color-primary-soft)] text-[var(--color-primary-soft-text)] hover:bg-[var(--color-primary-soft)]"
              :loading="payingId === p.id"
              :disabled="!!payingId"
              :aria-label="`Pagar ${p.description}`"
              data-testid="payable-pay"
              @click="pay(p)"
            >
              Pagar
            </UButton>
          </div>
        </template>
      </FinanceList>

      <!-- Painel lateral: despesas do mês por categoria -->
      <UCard
        v-if="summary"
        class="flex-[1_1_16rem] min-w-0"
        data-testid="payables-by-category"
      >
        <h2 class="text-h3 text-default">
          {{ categoriesPanelTitle(today) }}
        </h2>
        <p class="mt-0.5 mb-4 text-caption text-muted">
          Contas pagas e a pagar com vencimento no mês.
        </p>
        <p
          v-if="!summary.by_category.length"
          class="text-body text-muted"
        >
          Nenhuma conta com vencimento neste mês.
        </p>
        <ul
          v-else
          class="flex flex-col gap-3.5"
        >
          <li
            v-for="c in summary.by_category"
            :key="c.category"
          >
            <div class="flex justify-between gap-2 text-body">
              <span>{{ PAYABLE_CATEGORY_LABEL[c.category] }}</span>
              <span class="font-semibold tnum">{{ formatMoney(c.total_cents) }}</span>
            </div>
            <div
              class="mt-1.5 h-1 rounded-full bg-surface-sunken"
              aria-hidden="true"
            >
              <div
                class="h-1 rounded-full bg-[var(--color-primary-hover)]"
                :style="{ width: `${percentOf(c.total_cents, maxCategoryCents)}%` }"
              />
            </div>
          </li>
        </ul>
        <div class="flex justify-between gap-2 mt-4 pt-3 border-t border-subtle text-body">
          <span class="text-muted">Total do mês</span>
          <span class="font-semibold tnum">{{ formatMoney(summary.planned_month_cents) }}</span>
        </div>
      </UCard>
    </div>

    <PayableNewModal
      v-model:open="newOpen"
      @created="onCreated"
    />
  </div>
</template>
