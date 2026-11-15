<script setup lang="ts">
/**
 * Registra um pagamento de um orçamento aceito ou de uma cobrança de visita; o
 * valor padrão é o saldo devedor, ou `defaultCents` (a parcela a receber), e
 * `dueCents` segue como teto.
 */
import { ApiError } from '~/composables/useApi'
import type { Payment, PaymentMethod } from '~/types/api'

const props = defineProps<{
  open: boolean
  quoteId?: string
  visitChargeId?: string
  dueCents: number
  defaultCents?: number
  defaultMethod?: PaymentMethod
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'created': [payment: Payment]
}>()

const payments = usePayments()
const toast = useToast()

const form = reactive<PaymentForm>({ method: 'pix', installments: 1, amount: '', paid_at: '' })
const errors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, {
    method: props.defaultMethod ?? 'pix', installments: 1,
    amount: centsToPriceInput(props.defaultCents ?? props.dueCents), paid_at: todayInSaoPaulo(new Date())
  })
  errors.value = {}
  formError.value = null
}, { immediate: true })

async function submit() {
  errors.value = paymentFormErrors(form, props.dueCents)
  formError.value = null
  if (Object.keys(errors.value).length) return
  isSubmitting.value = true
  try {
    const created = await payments.pay(formToPaymentInput(props.visitChargeId ? { visitChargeId: props.visitChargeId } : { quoteId: props.quoteId ?? '' }, form))
    toast.add({ title: 'Pagamento registrado', color: 'success' })
    emit('created', created)
    emit('update:open', false)
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    errors.value = err.fields
    formError.value = Object.keys(err.fields).length ? null : err.message
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <UModal
    :open="open"
    title="Registrar pagamento"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard>
        <template #header>
          <h2 class="text-h1 text-default">
            Registrar pagamento
          </h2>
        </template>
        <form
          class="grid grid-cols-1 sm:grid-cols-2 gap-4"
          @submit.prevent="submit"
        >
          <UAlert
            v-if="formError"
            class="sm:col-span-2"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
          />
          <UFormField
            label="Forma de pagamento"
            name="method"
            required
            :error="errors.method"
          >
            <USelect
              v-model="form.method"
              :items="PAYMENT_METHOD_OPTIONS"
              value-key="value"
              class="w-full"
              data-testid="payment-method"
            />
          </UFormField>
          <UFormField
            v-if="form.method === 'credit_card'"
            label="Parcelas"
            name="installments"
            :error="errors.installments"
          >
            <USelect
              v-model="form.installments"
              :items="INSTALLMENT_OPTIONS"
              value-key="value"
              class="w-full"
              data-testid="payment-installments"
            />
          </UFormField>
          <UFormField
            label="Valor (R$)"
            name="amount_cents"
            required
            :hint="`Saldo: ${formatMoney(dueCents)}`"
            :error="errors.amount_cents"
          >
            <UInput
              v-model="form.amount"
              inputmode="decimal"
              autocomplete="off"
              class="w-full"
              data-testid="payment-amount"
            />
          </UFormField>
          <UFormField
            label="Data do pagamento"
            name="paid_at"
            required
            :error="errors.paid_at"
          >
            <UInput
              v-model="form.paid_at"
              type="date"
              class="w-full"
            />
          </UFormField>
          <button
            type="submit"
            class="hidden"
          />
        </form>
        <template #footer>
          <div class="flex justify-end gap-3">
            <UButton
              variant="outline"
              color="neutral"
              @click="emit('update:open', false)"
            >
              Cancelar
            </UButton>
            <UButton
              :loading="isSubmitting"
              data-testid="payment-submit"
              @click="submit"
            >
              Registrar
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
