<script setup lang="ts">
/** Pede o motivo da recusa (obrigatório, até 500 caracteres). */
const props = defineProps<{ open: boolean, loading?: boolean, error?: string }>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'confirm': [reason: string]
}>()

const reason = ref('')
const localError = ref('')

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  reason.value = ''
  localError.value = ''
})

function confirm() {
  if (!reason.value.trim()) {
    localError.value = 'Campo obrigatório'
    return
  }
  emit('confirm', reason.value.trim())
}
</script>

<template>
  <UModal
    :open="open"
    title="Recusar orçamento"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard>
        <template #header>
          <h2 class="text-h1 text-default">
            Recusar orçamento
          </h2>
        </template>
        <UFormField
          label="Motivo da recusa"
          name="reason"
          required
          :error="localError || error"
        >
          <UTextarea
            v-model="reason"
            maxlength="500"
            :rows="3"
            class="w-full"
          />
        </UFormField>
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
              :loading="loading"
              @click="confirm"
            >
              Recusar
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
