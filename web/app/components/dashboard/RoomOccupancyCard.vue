<script setup lang="ts">
/** Card de ocupação por sala do Início (JBK-136): medidores somando as últimas semanas. Todos os papéis. */
import type { Occupancy } from '~/types/api'
import type { ChartStateName } from '~/utils/charts'
import { roomsTable } from '~/utils/charts'

interface Props {
  state: ChartStateName
  occupancy: Occupancy | null
  errorMessage?: string
}

defineProps<Props>()

defineEmits<{ retry: [] }>()
</script>

<template>
  <StatCard
    icon="i-lucide-door-open"
    label="Ocupação por sala"
    :state="state"
    empty-title="Agenda sem horários"
    empty-description="Cadastre o horário de funcionamento e as salas para medir a ocupação."
    :error-message="errorMessage"
    data-testid="room-occupancy-card"
    @retry="$emit('retry')"
  >
    <template v-if="occupancy">
      <p class="mb-4 text-caption text-muted">
        Soma das últimas {{ occupancy.weeks.length }} semanas.
      </p>
      <RoomMeters :rooms="occupancy.rooms" />
      <ChartDataTable
        :table="roomsTable(occupancy.rooms, occupancy.weeks.length)"
        :visible="false"
      />
    </template>
  </StatCard>
</template>
