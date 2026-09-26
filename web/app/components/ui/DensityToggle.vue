<script setup lang="ts">
const { density, toggle } = useDensity()

const icon = computed(() =>
  density.value === 'compact' ? 'i-lucide-rows-2' : 'i-lucide-rows-4'
)

const label = computed(() =>
  density.value === 'compact'
    ? 'Visão confortável'
    : 'Visão compacta'
)
</script>

<template>
  <UButton
    variant="ghost"
    color="neutral"
    size="sm"
    :icon="icon"
    :aria-label="label"
    :title="label"
    @click="toggle"
  />
</template>
