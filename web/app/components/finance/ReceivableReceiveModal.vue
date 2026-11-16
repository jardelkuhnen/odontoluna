<script setup lang="ts">
/**
 * Registrar recebimento: abre com o saldo da conta, a data de hoje e a forma
 * prevista (PIX sem previsão). O valor não passa do saldo; um valor menor deixa
 * o restante em aberto. Usa o `POST /payments` do orçamento ou da cobrança de
 * visita e as validações do `PaymentCreateModal` (`paymentFormErrors`).
 */
import { ApiError } from '~/composables/useApi'
import type { Payment } from '~/types/api'
import type { ReceiveSummary } from '~/utils/receivables'

const props = defineProps<{ open: boolean, summary: ReceiveSummary }>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'received': [payment: Payment]
}>()

const payments = usePayments()
const toast = useToast()

const form = reactive<PaymentForm>(receiveFormDefaults(0, null, ''))
const errors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, receiveFormDefaults(props.summary.openCents, props.summary.method, todayInSaoPaulo(new Date())))
  errors.value = {}
  formError.value = null
}, { immediate: true })

async function submit() {
  errors.value = paymentFormErrors(form, props.summary.openCents)
  formError.value = null
  if (Object.keys(errors.value).length) return
  isSubmitting.value = true
  try {
    const created = await payments.pay(formToPaymentInput(props.summary.target, form))
    toast.add({ title: 'Recebimento registrado', color: 'success' })
    emit('received', created)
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
    title="Registrar recebimento"
    description="Registra o pagamento de uma conta a receber."
    :ui="{ content: 'max-w-[480px]' }"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard>
        <template #header>
          <div class="flex items-start justify-between gap-3">
            <h2 class="text-h1 text-default">
              Registrar recebimento
            </h2>
            <UButton
              variant="ghost"
              color="neutral"
              icon="i-lucide-x"
              aria-label="Fechar"
              @click="emit('update:open', false)"
            />
          </div>
        </template>

        <form
          class="flex flex-col gap-4"
          data-testid="receive-form"
          @submit.prevent="submit"
        >
          <dl class="grid grid-cols-2 gap-x-4 gap-y-3 m-0 px-4 py-3 rounded-token-md bg-surface-muted">
            <div>
              <dt class="text-caption text-muted">
                Paciente
              </dt>
              <dd class="mt-0.5 font-medium text-default">
                {{ summary.patientName }}
              </dd>
            </div>
            <div>
              <dt class="text-caption text-muted">
                Origem
              </dt>
              <dd class="mt-0.5 font-medium text-default">
                {{ summary.origin }}
              </dd>
            </div>
            <div>
              <dt class="text-caption text-muted">
                Vencimento
              </dt>
              <dd class="mt-0.5 flex flex-wrap items-center gap-2 font-medium text-default">
                <span class="tnum">{{ formatDate(summary.dueDate) }}</span>
                <StatusBadge
                  :role="installmentStatusRole(summary.status)"
                  :label="installmentStatusText(summary.status, summary.days)"
                  :dot="summary.status === 'overdue'"
                />
              </dd>
            </div>
            <div>
              <dt class="text-caption text-muted">
                {{ summary.amountLabel }}
              </dt>
              <dd class="mt-0.5 font-semibold text-default tnum">
                {{ formatMoney(summary.amountCents) }}
              </dd>
            </div>
          </dl>

          <UAlert
            v-if="formError"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
          />

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <UFormField
              label="Valor (R$)"
              name="amount_cents"
              required
              :hint="`Saldo: ${formatMoney(summary.openCents)}`"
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
                data-testid="payment-paid-at"
              />
            </UFormField>
          </div>
          <p class="-mt-2 text-caption text-muted">
            {{ partialPaymentHint(summary.unit) }}
          </p>

          <div
            class="grid grid-cols-1 gap-4"
            :class="form.method === 'credit_card' ? 'sm:grid-cols-2' : ''"
          >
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
          </div>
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
              data-testid="receive-submit"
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
