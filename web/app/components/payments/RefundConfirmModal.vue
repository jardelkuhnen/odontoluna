<script setup lang="ts">
/** Estorna parte ou todo um pagamento; motivo obrigatório. */
import { ApiError } from '~/composables/useApi'
import type { Payment } from '~/types/api'

const props = defineProps<{ open: boolean, payment: Payment | null, refundableCents: number }>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'refunded': [refund: Payment]
}>()

const payments = usePayments()
const toast = useToast()

const form = reactive<RefundForm>({ amount: '', reason: '' })
const errors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, { amount: centsToPriceInput(props.refundableCents), reason: '' })
  errors.value = {}
  formError.value = null
}, { immediate: true })

async function submit() {
  if (!props.payment) return
  errors.value = refundFormErrors(form, props.refundableCents)
  formError.value = null
  if (Object.keys(errors.value).length) return
  isSubmitting.value = true
  try {
    const refund = await payments.refund(props.payment.id, formToRefundInput(form))
    toast.add({ title: 'Estorno registrado', color: 'success' })
    emit('refunded', refund)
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
    title="Estornar pagamento"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard>
        <template #header>
          <h2 class="text-h1 text-default">
            Estornar pagamento
          </h2>
        </template>
        <div class="space-y-4">
          <UAlert
            v-if="formError"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
          />
          <UFormField
            label="Valor (R$)"
            name="amount_cents"
            required
            :hint="`Estornável: ${formatMoney(refundableCents)}`"
            :error="errors.amount_cents"
          >
            <UInput
              v-model="form.amount"
              inputmode="decimal"
              autocomplete="off"
              class="w-full"
              data-testid="refund-amount"
            />
          </UFormField>
          <UFormField
            label="Motivo"
            name="reason"
            required
            :error="errors.reason"
          >
            <UTextarea
              v-model="form.reason"
              maxlength="500"
              :rows="3"
              class="w-full"
              data-testid="refund-reason"
            />
          </UFormField>
        </div>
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
              color="error"
              :loading="isSubmitting"
              data-testid="refund-submit"
              @click="submit"
            >
              Estornar
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
