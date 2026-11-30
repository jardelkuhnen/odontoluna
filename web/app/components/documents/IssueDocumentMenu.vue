<script setup lang="ts">
/**
 * Menu "Emitir documento" da ficha do paciente. Hoje só "Nova Receita"; atestado,
 * declaração e TCLE entram nas próximas fatias (ADR 0015). Só admin e dentista
 * veem o menu; a API é quem garante (403 para a recepção).
 */
defineProps<{ patientId: string }>()
const emit = defineEmits<{ issued: [] }>()

const auth = useAuth()
const canIssue = computed(() => auth.hasRole(...CLINICAL_DOC_ISSUE_ROLES))
const isPrescriptionOpen = ref(false)

const items = [[{
  label: 'Nova Receita',
  icon: 'i-lucide-pill',
  onSelect: () => {
    isPrescriptionOpen.value = true
  }
}]]
</script>

<template>
  <div v-if="canIssue">
    <UDropdownMenu :items="items">
      <UButton
        icon="i-lucide-file-plus-2"
        trailing-icon="i-lucide-chevron-down"
        size="sm"
        data-testid="issue-document"
      >
        Emitir documento
      </UButton>
    </UDropdownMenu>
    <PrescriptionModal
      v-model:open="isPrescriptionOpen"
      :patient-id="patientId"
      @issued="emit('issued')"
    />
  </div>
</template>
