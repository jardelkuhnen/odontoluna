<script setup lang="ts">
/**
 * Selo do termo de atendimento da consulta concluída (Assinado ou Sem
 * assinatura) e, havendo termo, o botão Ver termo, que abre o PDF no
 * navegador pelo mesmo fluxo inline dos Documentos do paciente.
 */
import type { Appointment } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ appointment: Pick<Appointment, 'status' | 'signed' | 'signature_document_id'> }>()

const documents = useDocuments()
const toast = useToast()
const opening = ref(false)

const state = computed(() => signatureState(props.appointment))

async function open() {
  const id = props.appointment.signature_document_id
  if (!id) return
  opening.value = true
  try {
    await documents.view(id)
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    toast.add({ title: 'Erro', description: 'Não foi possível abrir o termo. Tente novamente.', color: 'error' })
  } finally {
    opening.value = false
  }
}
</script>

<template>
  <span
    v-if="state"
    class="inline-flex items-center gap-2"
    data-testid="appointment-signature"
  >
    <UBadge
      :color="state === 'signed' ? 'success' : 'neutral'"
      variant="soft"
      size="sm"
      :icon="state === 'signed' ? 'i-lucide-pen-line' : 'i-lucide-pen-off'"
      data-testid="signature-badge"
    >
      {{ state === 'signed' ? 'Assinado' : 'Sem assinatura' }}
    </UBadge>
    <UButton
      v-if="appointment.signature_document_id"
      variant="ghost"
      color="primary"
      size="xs"
      icon="i-lucide-file-text"
      :loading="opening"
      data-testid="view-term"
      @click="open"
    >
      Ver termo
    </UButton>
  </span>
</template>
