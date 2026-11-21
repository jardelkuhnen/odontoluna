<script setup lang="ts">
/**
 * Botões do próximo passo do atendimento (confirmar, chegada, atendimento,
 * conclusão, falta). O cancelamento fica no AppointmentModal, que pede o motivo.
 * Concluir abre o modal da baixa de estoque; consulta concluída pode ser
 * reaberta por admin e dentista, o que devolve os materiais ao estoque.
 */
import type { Appointment, AppointmentStatus } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{
  appointment: Appointment
  /** Chamado antes de abrir a conclusão (o AppointmentModal grava nota e procedimentos); false não abre. */
  beforeComplete?: () => Promise<boolean>
}>()

const emit = defineEmits<{ changed: [appointment: Appointment] }>()

const appointments = useAppointments()
const lowStock = useLowStock()
const auth = useAuth()
const toast = useToast()

const isCompleteOpen = ref(false)
const isReopenOpen = ref(false)
const canReopen = computed(() => props.appointment.status === 'completed' && auth.hasRole(...REOPEN_ROLES))

const steps = computed(() => nextSteps(props.appointment.status))
const pending = ref<AppointmentStatus | null>(null)

/** Falha da API: 403/5xx/rede já viram aviso no useApi; o resto aparece aqui. */
function showApiError(err: unknown) {
  if (!(err instanceof ApiError)) throw err
  if (err.status < 500 && err.status !== 403 && err.status !== 0) {
    toast.add({ title: 'Erro', description: err.message, color: 'error' })
  }
}

async function reopen() {
  pending.value = 'in_treatment'
  try {
    const updated = await appointments.reopen(props.appointment.id)
    toast.add({ title: 'Consulta reaberta', description: 'Os materiais voltaram ao estoque.', color: 'success' })
    isReopenOpen.value = false
    emit('changed', updated)
    lowStock.refresh()
  } catch (err) {
    showApiError(err)
  } finally {
    pending.value = null
  }
}

async function advance(status: AppointmentStatus) {
  if (status === 'completed') {
    pending.value = status
    try {
      if (!props.beforeComplete || await props.beforeComplete()) isCompleteOpen.value = true
    } finally {
      pending.value = null
    }
    return
  }
  pending.value = status
  try {
    const updated = await appointments.setStatus(props.appointment.id, status)
    toast.add({ title: STATUS_LABEL[updated.status], color: 'success' })
    emit('changed', updated)
  } catch (err) {
    showApiError(err)
  } finally {
    pending.value = null
  }
}
</script>

<template>
  <div
    v-if="steps.length || canReopen"
    class="flex flex-wrap gap-2"
    data-testid="status-actions"
  >
    <UButton
      v-for="(status, i) in steps"
      :key="status"
      :variant="i === 0 ? 'solid' : 'outline'"
      :color="i === 0 ? 'primary' : 'neutral'"
      size="sm"
      :icon="STATUS_ICON[status]"
      :loading="pending === status"
      :disabled="pending !== null"
      @click="advance(status)"
    >
      {{ STEP_LABEL[status] }}
    </UButton>
    <UButton
      v-if="canReopen"
      variant="outline"
      color="neutral"
      size="sm"
      icon="i-lucide-rotate-ccw"
      :disabled="pending !== null"
      data-testid="reopen-appointment"
      @click="isReopenOpen = true"
    >
      Reabrir consulta
    </UButton>

    <CompleteAppointmentModal
      v-model:open="isCompleteOpen"
      :appointment="appointment"
      @completed="emit('changed', $event)"
    />

    <UModal
      v-model:open="isReopenOpen"
      title="Reabrir consulta"
    >
      <template #content>
        <UCard>
          <template #header>
            <h2 class="text-h1 text-default">
              Reabrir a consulta?
            </h2>
          </template>
          <p class="text-body text-muted">
            A consulta volta para Em atendimento, os materiais da baixa voltam ao estoque e a cobrança da visita ainda não paga é cancelada. Se a cobrança já tiver pagamento, estorne o pagamento antes. Ao concluir de novo, a baixa e a cobrança são geradas outra vez.
          </p>
          <template #footer>
            <div class="flex justify-end gap-3">
              <UButton
                variant="outline"
                color="neutral"
                @click="isReopenOpen = false"
              >
                Cancelar
              </UButton>
              <UButton
                color="primary"
                :loading="pending === 'in_treatment'"
                data-testid="reopen-confirm"
                @click="reopen"
              >
                Reabrir
              </UButton>
            </div>
          </template>
        </UCard>
      </template>
    </UModal>
  </div>
</template>
