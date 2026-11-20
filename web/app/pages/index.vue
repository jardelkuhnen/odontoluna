<script setup lang="ts">
/** Início: indicadores da clínica (JBK-136). Receita só para admin (AGENTS.md §7); ocupação para todos. */
import { useChartData } from '~/composables/useChartData'

useSeoMeta({ title: 'Início · OdontoLuna' })

const { user, hasRole } = useAuth()

const firstName = computed(() => user.value?.name.split(' ')[0] ?? '')
const isAdmin = computed(() => hasRole('admin'))

const { revenue, occupancy, revenueState, occupancyState, revenueError, occupancyError, load }
  = useChartData({ revenue: isAdmin.value })

onMounted(load)
</script>

<template>
  <div>
    <PageHeader :title="`Olá, ${firstName}`" />

    <div class="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
      <RevenueCard
        v-if="isAdmin"
        :state="revenueState"
        :revenue="revenue"
        :error-message="revenueError ?? undefined"
        @retry="load"
      />
      <OccupancyCard
        :state="occupancyState"
        :occupancy="occupancy"
        :error-message="occupancyError ?? undefined"
        @retry="load"
      />
      <RoomOccupancyCard
        :state="occupancyState"
        :occupancy="occupancy"
        :error-message="occupancyError ?? undefined"
        @retry="load"
      />
    </div>
  </div>
</template>
