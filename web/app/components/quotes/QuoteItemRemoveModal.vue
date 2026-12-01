<script setup lang="ts">
/** Confirma a remoção de um item do orçamento; cancelar não altera nada. */
defineProps<{ open: boolean, description: string }>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'confirm': []
}>()
</script>

<template>
  <UModal
    :open="open"
    title="Remover item"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard data-testid="remove-item-confirm">
        <template #header>
          <h2 class="text-h1 text-default">
            Remover item
          </h2>
        </template>
        <p class="text-body text-default">
          Remover “{{ description }}” do orçamento? A mudança só vale depois de salvar o orçamento.
        </p>
        <template #footer>
          <div class="flex flex-col-reverse sm:flex-row sm:justify-end gap-3">
            <UButton
              variant="outline"
              color="neutral"
              data-testid="remove-item-cancel"
              @click="emit('update:open', false)"
            >
              Cancelar
            </UButton>
            <UButton
              color="error"
              icon="i-lucide-trash-2"
              data-testid="remove-item-confirm-button"
              @click="emit('confirm')"
            >
              Remover item
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
