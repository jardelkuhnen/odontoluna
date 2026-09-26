<script setup lang="ts">
interface Props {
  page: number
  totalPages: number
  total?: number
  pageSize?: number
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:page': [value: number]
}>()

const canPrev = computed(() => props.page > 1)
const canNext = computed(() => props.page < props.totalPages)

function prev() {
  if (canPrev.value) emit('update:page', props.page - 1)
}
function next() {
  if (canNext.value) emit('update:page', props.page + 1)
}
</script>

<template>
  <div
    v-if="totalPages > 1"
    class="flex items-center justify-between pt-4 mt-4 border-t border-subtle"
  >
    <span class="text-caption text-subtle tnum">
      Página {{ page }} de {{ totalPages }}
    </span>
    <div class="flex gap-2">
      <UButton
        variant="outline"
        color="neutral"
        size="sm"
        :disabled="!canPrev"
        icon="i-lucide-chevron-left"
        aria-label="Anterior"
        @click="prev"
      >
        <span class="hidden sm:inline">Anterior</span>
      </UButton>
      <UButton
        variant="outline"
        color="neutral"
        size="sm"
        :disabled="!canNext"
        trailing-icon="i-lucide-chevron-right"
        aria-label="Próxima"
        @click="next"
      >
        <span class="hidden sm:inline">Próxima</span>
      </UButton>
    </div>
  </div>
</template>
