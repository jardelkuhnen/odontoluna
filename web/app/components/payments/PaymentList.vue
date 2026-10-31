<script setup lang="ts">
/** Lançamentos do livro (pagamentos e estornos); estornar só em pagamento com saldo a devolver. */
import type { Payment } from '~/types/api'

const props = defineProps<{ payments: Payment[], canRefund?: boolean }>()

const emit = defineEmits<{ refund: [payment: Payment] }>()

const rows = computed(() => props.payments.map(p => ({
  payment: p,
  refundable: props.canRefund ? refundableCents(p, props.payments) : 0
})))
</script>

<template>
  <ul
    class="divide-y divide-[var(--color-border)] -my-2"
    data-testid="payment-list"
  >
    <li
      v-for="{ payment: p, refundable } in rows"
      :key="p.id"
      class="py-2 flex items-start justify-between gap-3"
    >
      <div class="min-w-0">
        <p class="text-ui text-default">
          {{ p.kind === 'refund' ? 'Estorno' : 'Pagamento' }} · {{ describeMethod(p.method, p.installments) }}
        </p>
        <p class="text-caption text-muted tnum">
          {{ formatDate(p.paid_at) }}
        </p>
        <p
          v-if="p.reason"
          class="text-caption text-muted"
        >
          {{ p.reason }}
        </p>
      </div>
      <div class="flex items-center gap-1 shrink-0">
        <Money
          :cents="p.kind === 'refund' ? -p.amount_cents : p.amount_cents"
          signed
          strong
        />
        <UButton
          v-if="refundable > 0"
          variant="ghost"
          color="neutral"
          size="xs"
          icon="i-lucide-undo-2"
          aria-label="Estornar"
          data-testid="refund-payment"
          @click="emit('refund', p)"
        />
      </div>
    </li>
  </ul>
</template>
