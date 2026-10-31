<script setup lang="ts">
/** Pede o motivo para encerrar o plano. */
import type { PlanCloseReason } from '~/types/api'

const props = defineProps<{ open: boolean, loading?: boolean, error?: string }>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'confirm': [reason: PlanCloseReason]
}>()

const reason = ref<PlanCloseReason>('cancelled')

watch(() => props.open, (isOpen) => {
  if (isOpen) reason.value = 'cancelled'
})
</script>

<template>
  <UModal
    :open="open"
    title="Encerrar plano"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard>
        <template #header>
          <h2 class="text-h1 text-default">
            Encerrar plano
          </h2>
        </template>
        <UFormField
          label="Motivo"
          name="reason"
          required
          :error="error"
        >
          <USelect
            v-model="reason"
            :items="CLOSE_REASON_OPTIONS.map(o => ({ value: o.value, label: o.label }))"
            class="w-full"
            data-testid="close-reason"
          />
        </UFormField>
        <p class="text-caption text-muted mt-3">
          O plano encerrado pode ser reaberto depois.
        </p>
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
              data-testid="confirm-close"
              @click="emit('confirm', reason)"
            >
              Encerrar
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
