<script setup lang="ts">
/**
 * "Próxima consulta" da ficha: a primeira consulta futura ainda aberta. A API
 * lista também as canceladas, concluídas e com falta; elas são puladas aqui.
 */
import type { Patient } from '~/types/api'

const props = defineProps<{ patient: Patient, archived?: boolean }>()

const appointments = useAppointments()
const roomsApi = useRooms()
const hoursApi = useClinicHours()

const { data: next, status, refresh } = await useAsyncData(
  () => `patient:${props.patient.id}:next-appointment`,
  async () => (await appointments.listByPatient(props.patient.id, 'upcoming', 10))
    .find(a => !isFinalStatus(a.status)) ?? null
)

// Agendar vale para os três papéis, como na agenda. Salas, dentistas e horários só são buscados quando o formulário abre.
const { data: scheduling, execute: loadScheduling } = useAsyncData(
  () => `patient:${props.patient.id}:scheduling`,
  async () => {
    const [rooms, professionals, clinicHours] = await Promise.all([
      roomsApi.list(), appointments.professionals(), hoursApi.list()
    ])
    return { rooms, clinicHours, professionals: professionals.map((p, i) => ({ ...p, color: dentistColor(i) })) }
  },
  { immediate: false }
)

const isCreateOpen = ref(false)

async function openCreate() {
  if (!scheduling.value) await loadScheduling()
  if (scheduling.value) isCreateOpen.value = true
}
</script>

<template>
  <SectionCard
    icon="i-lucide-calendar-clock"
    title="Próxima consulta"
  >
    <template
      v-if="!archived"
      #actions
    >
      <UButton
        size="xs"
        variant="soft"
        color="primary"
        icon="i-lucide-plus"
        data-testid="new-appointment"
        @click="openCreate"
      >
        Novo
      </UButton>
    </template>

    <USkeleton
      v-if="status === 'pending' && !next"
      class="h-12 w-full"
    />
    <div
      v-else-if="next"
      class="space-y-1"
      data-testid="next-appointment"
    >
      <p class="text-ui text-default tabular-nums">
        {{ formatDateTime(next.starts_at) }}
      </p>
      <p class="text-body text-muted">
        {{ next.dentist_name }} · {{ next.room_name }}
      </p>
      <UBadge
        color="neutral"
        variant="subtle"
        size="sm"
        :icon="STATUS_ICON[next.status]"
      >
        {{ STATUS_LABEL[next.status] }}
      </UBadge>
    </div>
    <p
      v-else
      class="text-body text-muted"
    >
      Nenhuma consulta futura.
    </p>

    <AppointmentModal
      v-if="scheduling"
      v-model:open="isCreateOpen"
      :locked-patient="patient"
      :rooms="scheduling.rooms"
      :professionals="scheduling.professionals"
      :clinic-hours="scheduling.clinicHours"
      @saved="refresh()"
    />
  </SectionCard>
</template>
