<script setup lang="ts">
/**
 * "Próxima consulta" da ficha: a primeira consulta futura ainda aberta. A API
 * lista também as canceladas, concluídas e com falta; elas são puladas aqui.
 */
const props = defineProps<{ patientId: string }>()

const appointments = useAppointments()

const { data: next, status } = await useAsyncData(
  () => `patient:${props.patientId}:next-appointment`,
  async () => (await appointments.listByPatient(props.patientId, 'upcoming', 10))
    .find(a => !isFinalStatus(a.status)) ?? null
)
</script>

<template>
  <SectionCard
    icon="i-lucide-calendar-clock"
    title="Próxima consulta"
  >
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
  </SectionCard>
</template>
