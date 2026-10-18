<script setup lang="ts">
/**
 * Botões do próximo passo do atendimento (confirmar, chegada, atendimento,
 * conclusão, falta). O cancelamento fica no AppointmentModal, que pede o motivo.
 */
import type { Appointment, AppointmentStatus } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ appointment: Appointment }>()

const emit = defineEmits<{ changed: [appointment: Appointment] }>()

const appointments = useAppointments()
const toast = useToast()

const steps = computed(() => nextSteps(props.appointment.status))
const pending = ref<AppointmentStatus | null>(null)

async function advance(status: AppointmentStatus) {
  pending.value = status
  try {
    const updated = await appointments.setStatus(props.appointment.id, status)
    toast.add({ title: STATUS_LABEL[updated.status], color: 'success' })
    emit('changed', updated)
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    // 403/5xx/rede já viram aviso no useApi.
    if (err.status < 500 && err.status !== 403 && err.status !== 0) {
      toast.add({ title: 'Erro', description: err.message, color: 'error' })
    }
  } finally {
    pending.value = null
  }
}
</script>

<template>
  <div
    v-if="steps.length"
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
  </div>
</template>
