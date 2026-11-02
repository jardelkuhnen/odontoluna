<script setup lang="ts">
/**
 * "Histórico de consultas" da ficha: as consultas anteriores do paciente, com
 * o status e, nas concluídas, o selo do termo (Assinado ou Sem assinatura) e
 * o botão Ver termo.
 */
import type { Patient } from '~/types/api'

const props = defineProps<{ patient: Patient }>()

const appointments = useAppointments()

const { data: items, status } = await useAsyncData(
  () => `patient:${props.patient.id}:past-appointments`,
  () => appointments.listByPatient(props.patient.id, 'past', 10)
)
</script>

<template>
  <SectionCard
    icon="i-lucide-history"
    title="Histórico de consultas"
  >
    <USkeleton
      v-if="status === 'pending' && !items"
      class="h-12 w-full"
    />
    <ul
      v-else-if="items?.length"
      class="divide-y divide-default"
      data-testid="appointment-history"
    >
      <li
        v-for="a in items"
        :key="a.id"
        class="py-2 flex flex-wrap items-center justify-between gap-2"
        data-testid="history-row"
      >
        <div class="min-w-0">
          <p class="text-ui text-default tabular-nums">
            {{ formatDateTime(a.starts_at) }}
          </p>
          <p class="text-caption text-muted truncate">
            {{ a.dentist_name }} · {{ STATUS_LABEL[a.status] }}
          </p>
        </div>
        <AppointmentSignature :appointment="a" />
      </li>
    </ul>
    <p
      v-else
      class="text-body text-muted"
    >
      Nenhuma consulta anterior.
    </p>
  </SectionCard>
</template>
