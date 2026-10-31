<script setup lang="ts">
/** Entrada de compra de um material, com custo unitário opcional. */
import type { Material } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ open: boolean, material: Material | null }>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': [material: Material]
}>()

const inventory = useInventory()
const toast = useToast()

const quantity = ref('')
const cost = ref('')
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  quantity.value = ''
  cost.value = ''
  fieldErrors.value = {}
  formError.value = null
}, { immediate: true })

function close() {
  emit('update:open', false)
}

async function save() {
  if (!props.material) return
  const errors: Record<string, string> = {}
  const qty = parseQuantity(quantity.value)
  if (qty === null || qty <= 0) errors.quantity = 'Informe uma quantidade maior que zero'
  const cents = cost.value.trim() ? parsePriceToCents(cost.value) : null
  if (cost.value.trim() && cents === null) errors.unit_cost_cents = 'Informe um valor, como 1,50'
  fieldErrors.value = errors
  formError.value = null
  if (Object.keys(errors).length || qty === null) return
  isSubmitting.value = true
  try {
    const saved = await inventory.receive(props.material.id, qty, cents)
    toast.add({ title: 'Entrada registrada', color: 'success' })
    close()
    emit('saved', saved)
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    if (Object.keys(err.fields).length) fieldErrors.value = err.fields
    else formError.value = err.message
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <UModal
    :open="open"
    title="Entrada de material"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard
        v-if="material"
        :ui="{ root: 'w-full max-w-md' }"
      >
        <template #header>
          <div class="flex items-center justify-between">
            <h2 class="text-h1 text-default">
              Entrada: {{ material.name }}
            </h2>
            <UButton
              variant="ghost"
              color="neutral"
              icon="i-lucide-x"
              size="sm"
              aria-label="Fechar"
              @click="close"
            />
          </div>
        </template>

        <form
          id="stock-entry-form"
          class="space-y-4"
          novalidate
          @submit.prevent="save"
        >
          <UAlert
            v-if="formError"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
          />
          <p class="text-body text-muted">
            Saldo atual: <span class="tnum text-default">{{ formatStock(material.balance, material.unit) }}</span>
          </p>
          <UFormField
            :label="`Quantidade (${unitLabel(material.unit, 2)})`"
            name="quantity"
            required
            :error="fieldErrors.quantity"
          >
            <UInput
              v-model="quantity"
              inputmode="decimal"
              autocomplete="off"
              class="w-full"
              data-testid="entry-quantity"
            />
          </UFormField>
          <UFormField
            label="Custo por unidade (R$)"
            name="unit_cost_cents"
            hint="Opcional"
            :error="fieldErrors.unit_cost_cents"
          >
            <UInput
              v-model="cost"
              inputmode="decimal"
              placeholder="1,50"
              autocomplete="off"
              class="w-full"
            />
          </UFormField>
        </form>

        <template #footer>
          <div class="flex justify-end gap-3">
            <UButton
              variant="outline"
              color="neutral"
              @click="close"
            >
              Cancelar
            </UButton>
            <UButton
              type="submit"
              form="stock-entry-form"
              color="primary"
              :loading="isSubmitting"
              data-testid="entry-save"
            >
              Registrar entrada
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
