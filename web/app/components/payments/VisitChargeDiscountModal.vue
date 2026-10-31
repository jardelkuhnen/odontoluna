<script setup lang="ts">
/** Desconto pontual numa visita (cortesia): motivo obrigatório; 100% deixa a visita de graça. */
import { ApiError } from '~/composables/useApi'
import type { VisitCharge } from '~/types/api'

const props = defineProps<{ open: boolean, charge: VisitCharge | null }>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': [charge: VisitCharge]
}>()

const api = useVisitCharges()
const toast = useToast()

const form = reactive<DiscountForm>({ amount: '', reason: '' })
const errors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

watch(() => [props.open, props.charge?.id] as const, ([isOpen]) => {
  if (!isOpen || !props.charge) return
  Object.assign(form, {
    amount: props.charge.discount_cents ? centsToPriceInput(props.charge.discount_cents) : '',
    reason: ''
  })
  errors.value = {}
  formError.value = null
}, { immediate: true })

async function submit() {
  if (!props.charge) return
  errors.value = discountFormErrors(form, props.charge.amount_cents)
  formError.value = null
  if (Object.keys(errors.value).length) return
  isSubmitting.value = true
  try {
    const saved = await api.discount(props.charge.id, formToDiscountInput(form))
    toast.add({ title: 'Desconto lançado', color: 'success' })
    emit('saved', saved)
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
    title="Desconto na visita"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard>
        <template #header>
          <h2 class="text-h1 text-default">
            Desconto na visita
          </h2>
        </template>
        <form
          v-if="charge"
          class="grid grid-cols-1 gap-4"
          @submit.prevent="submit"
        >
          <UAlert
            v-if="formError"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
          />
          <UFormField
            label="Desconto (R$)"
            name="discount_cents"
            :hint="`Valor da visita: ${formatMoney(charge.amount_cents)}`"
            :error="errors.discount_cents"
          >
            <UInput
              v-model="form.amount"
              inputmode="decimal"
              autocomplete="off"
              placeholder="0,00"
              class="w-full"
              data-testid="discount-amount"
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
              :rows="2"
              class="w-full"
              data-testid="discount-reason"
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
              data-testid="discount-submit"
              @click="submit"
            >
              Lançar desconto
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
