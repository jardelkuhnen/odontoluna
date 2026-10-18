<script setup lang="ts">
/**
 * AppointmentBlock — conteúdo do bloco da consulta na grade: estado,
 * paciente, horário e, conforme a altura, sala e dentista.
 */
import type { AgendaBlock } from '~/composables/useAppointments'

const props = defineProps<{
  block: AgendaBlock
  /** Segunda linha: a sala na visão diária, sala e dentista na semanal. */
  detail: string
}>()

const a = computed(() => props.block.appointment)
const time = computed(() => `${minutesToTime(props.block.start)}–${minutesToTime(props.block.end)}`)
// Até 30 min cabe uma linha; acima disso, horário e detalhe.
const tall = computed(() => props.block.end - props.block.start > 30)
</script>

<template>
  <div
    class="px-1.5 py-0.5 h-full flex flex-col min-w-0 text-default"
    :class="{ 'text-muted': a.status === 'completed' || a.status === 'no_show' }"
  >
    <div class="flex items-center gap-1 min-w-0">
      <UIcon
        v-if="a.status !== 'scheduled'"
        :name="STATUS_ICON[a.status]"
        class="w-3 h-3 shrink-0"
        :aria-label="STATUS_LABEL[a.status]"
      />
      <span class="text-xs font-medium truncate">{{ a.patient_name }}</span>
      <span
        v-if="!tall"
        class="text-xs text-muted tnum shrink-0"
      >{{ minutesToTime(block.start) }}</span>
    </div>
    <template v-if="tall">
      <span class="text-xs text-muted tnum truncate">{{ time }}</span>
      <span class="text-xs text-subtle truncate">{{ detail }}</span>
    </template>
  </div>
</template>
