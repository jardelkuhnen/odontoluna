<script setup lang="ts">
/**
 * Ajuste de inventário: a pessoa informa a contagem física e o motivo; a API
 * lança a diferença sobre o saldo.
 */
import type { Material } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ open: boolean, material: Material | null }>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': [material: Material]
}>()

const inventory = useInventory()
const toast = useToast()

const counted = ref('')
const reason = ref('')
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  counted.value = props.material ? quantityToInput(props.material.balance < 0 ? 0 : props.material.balance) : ''
  reason.value = ''
  fieldErrors.value = {}
  formError.value = null
}, { immediate: true })

function close() {
  emit('update:open', false)
}

async function save() {
  if (!props.material) return
  const errors: Record<string, string> = {}
  const value = parseQuantity(counted.value)
  if (value === null) errors.counted = 'Informe a contagem, como 10 ou 2,5'
  if (!reason.value.trim()) errors.reason = 'Informe o motivo do ajuste'
  fieldErrors.value = errors
  formError.value = null
  if (Object.keys(errors).length || value === null) return
  isSubmitting.value = true
  try {
    const saved = await inventory.adjust(props.material.id, value, reason.value)
    toast.add({ title: 'Ajuste registrado', color: 'success' })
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
    title="Ajuste de inventário"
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
              Ajuste: {{ material.name }}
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
          id="stock-adjust-form"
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
            Saldo no sistema: <span class="tnum text-default">{{ formatStock(material.balance, material.unit) }}</span>
          </p>
          <UFormField
            :label="`Contagem física (${unitLabel(material.unit, 2)})`"
            name="counted"
            required
            :error="fieldErrors.counted"
          >
            <UInput
              v-model="counted"
              inputmode="decimal"
              autocomplete="off"
              class="w-full"
              data-testid="adjust-counted"
            />
          </UFormField>
          <UFormField
            label="Motivo"
            name="reason"
            required
            :error="fieldErrors.reason"
          >
            <UTextarea
              v-model="reason"
              :rows="2"
              :maxlength="500"
              placeholder="Ex.: contagem do mês, perda, quebra"
              class="w-full"
              data-testid="adjust-reason"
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
              form="stock-adjust-form"
              color="primary"
              :loading="isSubmitting"
              data-testid="adjust-save"
            >
              Registrar ajuste
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
