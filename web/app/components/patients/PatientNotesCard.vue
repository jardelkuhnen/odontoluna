<script setup lang="ts">
/** "Notas" da ficha: notas das visitas, da mais recente para a mais antiga. Só admin e dentista. */
const props = defineProps<{ patientId: string }>()

const visitNotes = useVisitNotes()

const { data: notes, status } = await useAsyncData(
  () => `patient:${props.patientId}:notes`,
  async () => (await visitNotes.listByPatient(props.patientId)).data
)
</script>

<template>
  <SectionCard
    icon="i-lucide-notebook-pen"
    title="Notas"
  >
    <USkeleton
      v-if="status === 'pending' && !notes"
      class="h-16 w-full"
    />
    <ul
      v-else-if="notes?.length"
      class="space-y-3"
      data-testid="patient-notes"
    >
      <li
        v-for="n in notes"
        :key="n.id"
        class="space-y-1"
      >
        <p class="text-caption text-muted tabular-nums">
          {{ formatDate(n.appointment_starts_at) }} · {{ n.author_name ?? 'Autor removido' }}
        </p>
        <p class="text-body text-default whitespace-pre-line">
          {{ n.body }}
        </p>
      </li>
    </ul>
    <p
      v-else
      class="text-body text-muted"
    >
      Nenhuma nota de visita.
    </p>
  </SectionCard>
</template>
