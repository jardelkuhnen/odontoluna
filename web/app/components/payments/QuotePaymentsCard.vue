<script setup lang="ts">
/**
 * Saldo e pagamentos de um orçamento aceito (cartão da página do orçamento).
 * Registrar e estornar: admin e recepção.
 */
import type { Payment, Quote } from '~/types/api'

const props = defineProps<{ quote: Pick<Quote, 'id' | 'patient_id'> }>()

const payments = usePayments()
const auth = useAuth()

const { data, refresh } = await useAsyncData(
  () => quotePaymentsKey(props.quote.id),
  async () => {
    const [balance, statement] = await Promise.all([
      payments.balance(props.quote.id), payments.statement(props.quote.patient_id)
    ])
    return { balance, ledger: statement.payments.filter(p => p.quote_id === props.quote.id) }
  }
)

const canWrite = computed(() => auth.hasRole(...PAYMENT_WRITE_ROLES))
const isPayOpen = ref(false)
const refunding = ref<Payment | null>(null)
const isRefundOpen = ref(false)
const refundable = computed(() => refunding.value && data.value
  ? refundableCents(refunding.value, data.value.ledger)
  : 0)

/** Pagamento e estorno mudam o que cada parcela já recebeu: atualiza este card e o de parcelas. */
async function refreshAll() {
  await Promise.all([refresh(), refreshNuxtData(quoteInstallmentsKey(props.quote.id))])
}

function startRefund(p: Payment) {
  refunding.value = p
  isRefundOpen.value = true
}
</script>

<template>
  <SectionCard
    icon="i-lucide-wallet"
    title="Pagamentos"
  >
    <template
      v-if="canWrite && data && data.balance.due_cents > 0"
      #actions
    >
      <UButton
        size="xs"
        variant="soft"
        color="primary"
        icon="i-lucide-plus"
        data-testid="new-payment"
        @click="isPayOpen = true"
      >
        Registrar
      </UButton>
    </template>

    <template v-if="data">
      <dl class="space-y-2 text-body mb-3">
        <div class="flex justify-between">
          <dt class="text-muted">
            Total
          </dt>
          <dd><Money :cents="data.balance.total_cents" /></dd>
        </div>
        <div class="flex justify-between">
          <dt class="text-muted">
            Pago
          </dt>
          <dd><Money :cents="data.balance.paid_cents" /></dd>
        </div>
        <div class="flex justify-between">
          <dt class="text-muted">
            Estornado
          </dt>
          <dd><Money :cents="data.balance.refunded_cents" /></dd>
        </div>
        <div class="flex justify-between border-t border-[var(--color-border)] pt-2 text-ui">
          <dt>Saldo devedor</dt>
          <dd data-testid="balance-due">
            <Money
              :cents="data.balance.due_cents"
              strong
            />
          </dd>
        </div>
      </dl>
      <PaymentList
        v-if="data.ledger.length"
        :payments="data.ledger"
        :can-refund="canWrite"
        @refund="startRefund"
      />
      <p
        v-else
        class="text-body text-muted"
      >
        Nenhum pagamento ainda.
      </p>

      <PaymentCreateModal
        v-model:open="isPayOpen"
        :quote-id="quote.id"
        :due-cents="data.balance.due_cents"
        @created="refreshAll()"
      />
      <RefundConfirmModal
        v-model:open="isRefundOpen"
        :payment="refunding"
        :refundable-cents="refundable"
        @refunded="refreshAll()"
      />
    </template>
    <USkeleton
      v-else
      class="h-24 w-full"
    />
  </SectionCard>
</template>
