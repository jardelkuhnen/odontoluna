<script setup lang="ts">
// PROTÓTIPO JBK-136. Lista de medidores: uma linha por sala, barra fina (8px) com trilho no tom
// suave do mesmo primário, valor ao lado. Serve para "por sala" e cabe em card pequeno.
import type { OccupancyRoom } from '~/utils/prototypes/jbk136'
import { occupancyPct, formatPct } from '~/utils/prototypes/jbk136'

defineProps<{ rooms: OccupancyRoom[] }>()
</script>

<template>
  <ul class="space-y-4">
    <li
      v-for="room in rooms"
      :key="room.name"
    >
      <div class="flex items-baseline justify-between gap-3">
        <span class="text-body text-default truncate">{{ room.name }}</span>
        <span class="text-body tnum shrink-0">
          <span class="font-semibold text-default">{{ formatPct(occupancyPct(room.bookedHours, room.capacityHours)) }}</span>
          <span class="text-muted"> · {{ room.bookedHours }} de {{ room.capacityHours }} h</span>
        </span>
      </div>
      <div
        class="mt-1.5 h-2 rounded-token-pill bg-[var(--color-primary-soft)] overflow-hidden"
        role="meter"
        :aria-label="`${room.name}: ${formatPct(occupancyPct(room.bookedHours, room.capacityHours))} ocupada`"
        aria-valuemin="0"
        aria-valuemax="100"
        :aria-valuenow="Math.round(occupancyPct(room.bookedHours, room.capacityHours))"
      >
        <div
          class="h-full rounded-token-pill bg-[var(--color-primary-hover)]"
          :style="{ width: `${occupancyPct(room.bookedHours, room.capacityHours)}%` }"
        />
      </div>
    </li>
  </ul>
</template>
