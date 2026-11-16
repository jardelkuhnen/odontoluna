<script setup lang="ts">
/**
 * Parcelas de um orçamento aceito (card da página do orçamento): lista com a
 * situação de cada uma e o botão do modal de parcelamento. Parcelar, editar e
 * receber: admin e recepção; o dentista só vê.
 */
import type { Quote } from '~/types/api'

const props = defineProps<{ quote: Pick<Quote, 'id' | 'number' | 'patient_name' | 'decided_at'> }>()

const installmentsApi = useInstallments()
const payments = usePayments()
const auth = useAuth()

const { data, refresh } = await useAsyncData(
  () => quoteInstallmentsKey(props.quote.id),
  async () => {
    const [installments, balance] = await Promise.all([
      installmentsApi.list(props.quote.id), payments.balance(props.quote.id)
    ])
    return { installments, balance }
  }
)

const canWrite = computed(() => auth.hasRole(...PAYMENT_WRITE_ROLES))
const hasInstallments = computed(() => !!data.value?.installments.length)
const receiveIndex = computed(() => data.value ? firstOpenIndex(data.value.installments) : -1)
const receiving = computed(() => data.value?.installments[receiveIndex.value] ?? null)
const receiveSummary = computed(() => data.value && receiving.value
  ? installmentReceiveSummary(props.quote, receiving.value, data.value.installments.length, data.value.balance.due_cents)
  : null)

const isModalOpen = ref(false)
const isPayOpen = ref(false)

/** Parcelas e pagamentos mudam juntos: atualiza este card e o de pagamentos. */
async function refreshAll() {
  await Promise.all([refresh(), refreshNuxtData(quotePaymentsKey(props.quote.id))])
}
</script>

<template>
  <SectionCard
    icon="i-lucide-calendar-clock"
    title="Parcelas"
  >
    <template
      v-if="data && hasInstallments"
      #subtitle
    >
      {{ installmentsSubtitle(data.installments) }}
    </template>
    <template
      v-if="canWrite && data && hasInstallments"
      #actions
    >
      <UButton
        size="xs"
        variant="soft"
        color="primary"
        icon="i-lucide-pencil"
        data-testid="edit-installments"
        @click="isModalOpen = true"
      >
        Editar parcelas
      </UButton>
    </template>

    <template v-if="data">
      <div
        v-if="hasInstallments"
        class="overflow-x-auto -mx-1 px-1"
      >
        <div
          class="min-w-[640px]"
          role="table"
          aria-label="Parcelas do orçamento"
          data-testid="installments-list"
        >
          <div
            role="row"
            class="grid grid-cols-[64px_96px_minmax(0,1fr)_100px_150px_84px] gap-x-3 items-center py-2 text-caption font-semibold text-muted"
          >
            <span role="columnheader">Parcela</span>
            <span role="columnheader">Vencimento</span>
            <span role="columnheader">Forma</span>
            <span
              role="columnheader"
              class="text-right"
            >Valor</span>
            <span role="columnheader">Situação</span>
            <span
              role="columnheader"
              class="text-right"
            >Ação</span>
          </div>
          <div
            v-for="(i, index) in data.installments"
            :key="i.id"
            role="row"
            class="grid grid-cols-[64px_96px_minmax(0,1fr)_100px_150px_84px] gap-x-3 items-center min-h-12 py-1.5 border-t border-[var(--color-border)] text-body"
            :data-testid="`installment-${i.number}`"
          >
            <span
              role="cell"
              class="text-ui tnum"
            >{{ i.number }} de {{ data.installments.length }}</span>
            <span
              role="cell"
              class="tnum"
            >{{ formatDate(i.due_date) }}</span>
            <span
              role="cell"
              class="text-muted"
            >{{ i.method ? PAYMENT_METHOD_LABEL[i.method] : '—' }}</span>
            <span
              role="cell"
              class="text-right whitespace-nowrap"
            >
              <Money
                :cents="isPartlyPaid(i) ? i.open_cents : i.amount_cents"
                strong
              />
              <span
                v-if="isPartlyPaid(i)"
                class="block text-caption text-muted tnum"
              >de {{ formatMoney(i.amount_cents) }}</span>
            </span>
            <span role="cell">
              <StatusBadge
                :role="installmentStatusRole(i.status)"
                :label="installmentStatusText(i.status, i.days)"
                :dot="i.status === 'overdue'"
              />
            </span>
            <span
              role="cell"
              class="flex justify-end"
            >
              <UButton
                v-if="canWrite && index === receiveIndex"
                size="sm"
                class="bg-[var(--color-primary-soft)] text-[var(--color-primary-soft-text)] hover:bg-[var(--color-primary-soft)]"
                :aria-label="`Receber a parcela ${i.number} de ${data.installments.length}`"
                data-testid="receive-installment"
                @click="isPayOpen = true"
              >
                Receber
              </UButton>
            </span>
          </div>
        </div>
      </div>

      <div
        v-else-if="data.balance.due_cents > 0"
        class="flex flex-col items-start gap-3"
      >
        <p class="text-body text-muted">
          Este orçamento ainda não tem parcelas. O saldo de {{ formatMoney(data.balance.due_cents) }} aparece no Financeiro
          como uma única conta, com vencimento em {{ formatDate(quote.decided_at) }}.
        </p>
        <UButton
          v-if="canWrite"
          size="md"
          variant="soft"
          color="primary"
          icon="i-lucide-plus"
          data-testid="new-installments"
          @click="isModalOpen = true"
        >
          Parcelar orçamento
        </UButton>
      </div>
      <p
        v-else
        class="text-body text-muted"
      >
        Este orçamento não tem parcelas e já está quitado.
      </p>

      <QuoteInstallmentsModal
        v-model:open="isModalOpen"
        :quote="quote"
        :total-cents="data.balance.total_cents"
        :received-cents="data.balance.total_cents - data.balance.due_cents"
        :installments="data.installments"
        @saved="refreshAll()"
      />
      <ReceivableReceiveModal
        v-if="receiveSummary"
        v-model:open="isPayOpen"
        :summary="receiveSummary"
        @received="refreshAll()"
      />
    </template>
    <USkeleton
      v-else
      class="h-24 w-full"
    />
  </SectionCard>
</template>
