<script setup lang="ts">
/** Lança um reajuste da manutenção: novo valor e data de início (hoje ou depois). */
import type { PlanItem } from '~/types/api'

const props = defineProps<{
  open: boolean
  item: PlanItem | null
  loading?: boolean
  /** Erros da API (`price_cents`, `starts_on`). */
  errors?: Record<string, string>
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'save': [input: { price_cents: number, starts_on: string }]
}>()

const form = reactive<PriceForm>({ price: '', starts_on: '' })
const localErrors = ref<Record<string, string>>({})
const today = ref('')
const shownErrors = computed(() => ({ ...props.errors, ...localErrors.value }))

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  today.value = todayInSaoPaulo(new Date())
  form.price = props.item?.current_price_cents ? centsToPriceInput(props.item.current_price_cents) : ''
  form.starts_on = today.value
  localErrors.value = {}
})

function save() {
  localErrors.value = priceFormErrors(form, today.value)
  if (Object.keys(localErrors.value).length) return
  emit('save', formToPriceInput(form))
}
</script>

<template>
  <UModal
    :open="open"
    title="Novo reajuste"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard>
        <template #header>
          <h2 class="text-h1 text-default">
            Novo reajuste
          </h2>
        </template>
        <form
          id="price-form"
          class="space-y-4"
          novalidate
          @submit.prevent="save"
        >
          <p class="text-body text-muted">
            {{ item?.description }} — vale hoje: <Money :cents="item?.current_price_cents" />
          </p>
          <UFormField
            label="Novo valor por visita (R$)"
            name="price_cents"
            required
            :error="shownErrors.price_cents"
          >
            <UInput
              v-model="form.price"
              inputmode="decimal"
              placeholder="220,00"
              autocomplete="off"
              class="w-full"
              data-testid="price-value"
            />
          </UFormField>
          <UFormField
            label="Vale a partir de"
            name="starts_on"
            required
            :error="shownErrors.starts_on"
          >
            <UInput
              v-model="form.starts_on"
              type="date"
              :min="today"
              class="w-full"
              data-testid="price-starts-on"
            />
          </UFormField>
          <p class="text-caption text-muted">
            O orçamento aceito não muda. O que já foi cobrado também não.
          </p>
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
              type="submit"
              form="price-form"
              color="primary"
              :loading="loading"
              data-testid="save-price"
            >
              Lançar reajuste
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
