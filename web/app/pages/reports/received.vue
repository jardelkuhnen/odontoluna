<script setup lang="ts">
/** /reports/received — total recebido e divisão por forma de pagamento no período. Só admin (AGENTS.md §7). */
import type { ReceivedReport } from '~/types/api'

definePageMeta({ roles: ['admin'] })

useSeoMeta({ title: 'Recebimentos · OdontoLuna' })

const reports = useReports()

const range = reactive<DateRange>(defaultRange(new Date()))
const errors = computed(() => rangeErrors(range))
const hasErrors = computed(() => Object.keys(errors.value).length > 0)

const report = ref<ReceivedReport | null>(null)
const isLoading = ref(false)
const loadError = ref<string | null>(null)

async function load() {
  if (hasErrors.value) return
  isLoading.value = true
  loadError.value = null
  try {
    report.value = await reports.received({ from: range.from, to: range.to })
  } catch (e) {
    report.value = null
    loadError.value = (e as { message?: string }).message || 'Não foi possível carregar o relatório.'
  } finally {
    isLoading.value = false
  }
}

onMounted(load)

const methods = computed(() =>
  [...(report.value?.by_method ?? [])].sort((a, b) => b.net_cents - a.net_cents)
)
</script>

<template>
  <div>
    <PageHeader
      title="Recebimentos"
      subtitle="Total recebido no período e divisão por forma de pagamento."
    />

    <form
      class="flex flex-col sm:flex-row sm:items-end gap-3 mb-6"
      @submit.prevent="load"
    >
      <UFormField
        label="De"
        :error="errors.from"
      >
        <UInput
          v-model="range.from"
          type="date"
          data-testid="range-from"
        />
      </UFormField>
      <UFormField
        label="Até"
        :error="errors.to"
      >
        <UInput
          v-model="range.to"
          type="date"
          data-testid="range-to"
        />
      </UFormField>
      <UButton
        type="submit"
        color="primary"
        icon="i-lucide-search"
        :loading="isLoading"
        :disabled="hasErrors"
        data-testid="apply-range"
      >
        Aplicar
      </UButton>
    </form>

    <UAlert
      v-if="loadError"
      color="error"
      variant="soft"
      icon="i-lucide-triangle-alert"
      :title="loadError"
      class="mb-6"
    />

    <div
      v-if="report"
      class="space-y-6"
    >
      <dl class="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <div class="p-4 rounded-token-md bg-surface">
          <dt class="text-caption text-muted">
            Recebido
          </dt>
          <dd
            class="text-h2"
            data-testid="total-received"
          >
            <Money
              :cents="report.received_cents"
              strong
            />
          </dd>
        </div>
        <div class="p-4 rounded-token-md bg-surface">
          <dt class="text-caption text-muted">
            Estornado
          </dt>
          <dd
            class="text-h2"
            data-testid="total-refunded"
          >
            <Money :cents="report.refunded_cents" />
          </dd>
        </div>
        <div class="p-4 rounded-token-md bg-surface">
          <dt class="text-caption text-muted">
            Líquido
          </dt>
          <dd
            class="text-h2"
            data-testid="total-net"
          >
            <Money
              :cents="report.net_cents"
              strong
            />
          </dd>
        </div>
      </dl>

      <SectionCard
        icon="i-lucide-wallet"
        title="Por forma de pagamento"
      >
        <EmptyState
          v-if="!methods.length"
          icon="i-lucide-wallet"
          title="Nenhum pagamento no período"
          description="Troque as datas para ver outro período."
        />
        <table
          v-else
          class="w-full text-ui"
          data-testid="by-method"
        >
          <thead class="text-caption text-muted">
            <tr>
              <th class="text-left font-normal py-2">
                Forma
              </th>
              <th class="text-right font-normal py-2 pl-3">
                Recebido
              </th>
              <th class="text-right font-normal py-2 pl-3 max-sm:hidden">
                Estornado
              </th>
              <th class="text-right font-normal py-2 pl-3">
                Líquido
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="m in methods"
              :key="m.method"
              class="border-t border-subtle"
            >
              <td class="py-2">
                {{ PAYMENT_METHOD_LABEL[m.method] }}
              </td>
              <td class="py-2 pl-3 text-right">
                <Money :cents="m.received_cents" />
              </td>
              <td class="py-2 pl-3 text-right max-sm:hidden">
                <Money :cents="m.refunded_cents" />
              </td>
              <td class="py-2 pl-3 text-right">
                <Money
                  :cents="m.net_cents"
                  strong
                />
              </td>
            </tr>
          </tbody>
        </table>
      </SectionCard>
    </div>
  </div>
</template>
