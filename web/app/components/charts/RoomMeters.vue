<script setup lang="ts">
/** Medidores por sala (JBK-136): barra fina com trilho no tom suave do primário e o valor ao lado. */
import type { OccupancyRoom } from '~/types/api'
import { formatMinutes, formatPct, occupancyPct } from '~/utils/charts'

defineProps<{ rooms: OccupancyRoom[] }>()

function pct(room: OccupancyRoom): number {
  return occupancyPct(room.booked_minutes, room.capacity_minutes)
}
</script>

<template>
  <ul
    class="space-y-4"
    data-testid="room-meters"
  >
    <li
      v-for="room in rooms"
      :key="room.id"
    >
      <div class="flex items-baseline justify-between gap-3">
        <span class="text-body text-default truncate">{{ room.name }}</span>
        <span class="text-body tnum shrink-0">
          <span class="font-semibold text-default">{{ formatPct(pct(room)) }}</span>
          <span class="text-muted"> · {{ formatMinutes(room.booked_minutes) }} de {{ formatMinutes(room.capacity_minutes) }}</span>
        </span>
      </div>
      <div
        class="mt-1.5 h-2 rounded-token-pill bg-[var(--color-primary-soft)] overflow-hidden"
        role="meter"
        :aria-label="`${room.name}: ${formatPct(pct(room))} ocupada`"
        aria-valuemin="0"
        aria-valuemax="100"
        :aria-valuenow="Math.round(pct(room))"
      >
        <div
          class="h-full rounded-token-pill bg-[var(--color-primary-hover)]"
          :style="{ width: `${Math.min(pct(room), 100)}%` }"
        />
      </div>
    </li>
  </ul>
</template>
