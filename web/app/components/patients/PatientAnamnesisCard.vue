<script setup lang="ts">
/**
 * Card da anamnese na ficha. Admin e dentista editam; a recepção vê com a
 * etiqueta "Somente leitura" (o backend recusa o PUT com 403).
 */
import type { Anamnesis } from '~/types/api'

interface Props {
  /** undefined: carregando; null: ainda não preenchida. */
  anamnesis: Anamnesis | null | undefined
  canEdit: boolean
}

const props = defineProps<Props>()
const emit = defineEmits<{ edit: [] }>()

const conditions = computed(() => CONDITION_OPTIONS
  .filter(c => props.anamnesis?.conditions.includes(c.value))
  .map(c => ({ ...c, role: c.severity ?? 'neutral' as const })))
</script>

<template>
  <UCard
    id="anamnese"
    role="region"
    aria-labelledby="anamnesis-title"
    class="scroll-mt-32"
  >
    <template #header>
      <div class="flex items-center justify-between gap-3">
        <div class="flex items-center gap-2 min-w-0">
          <UIcon
            name="i-lucide-clipboard-list"
            class="w-5 h-5 text-default shrink-0"
            aria-hidden="true"
          />
          <h2
            id="anamnesis-title"
            class="text-h2 text-default truncate"
          >
            Anamnese
          </h2>
        </div>
        <UButton
          v-if="canEdit"
          variant="soft"
          color="primary"
          icon="i-lucide-pencil"
          size="sm"
          data-testid="edit-anamnesis"
          @click="emit('edit')"
        >
          {{ anamnesis ? 'Editar anamnese' : 'Preencher anamnese' }}
        </UButton>
        <span
          v-else
          class="inline-flex items-center gap-1.5 rounded-token-pill bg-surface-muted px-2.5 py-1 text-caption text-muted"
          data-testid="anamnesis-readonly"
        >
          <UIcon
            name="i-lucide-lock"
            class="w-3.5 h-3.5"
            aria-hidden="true"
          />
          Somente leitura
        </span>
      </div>
    </template>

    <USkeleton
      v-if="anamnesis === undefined"
      class="h-24 w-full"
    />

    <p
      v-else-if="anamnesis === null"
      class="text-body text-muted"
    >
      Anamnese ainda não preenchida.
      <template v-if="!canEdit">
        Só admin e dentista preenchem a anamnese.
      </template>
    </p>

    <template v-else>
      <dl class="divide-y divide-[var(--color-border-subtle)]">
        <div class="anamnesis-row">
          <dt class="anamnesis-dt">
            Alergias
          </dt>
          <dd class="flex flex-wrap gap-1.5">
            <StatusBadge
              v-for="a in anamnesis.allergies"
              :key="a"
              role="danger"
              icon="i-lucide-triangle-alert"
              :label="a"
              size="sm"
            />
            <span
              v-if="!anamnesis.allergies.length"
              class="text-body text-muted"
            >Nenhuma registrada</span>
          </dd>
        </div>
        <div class="anamnesis-row">
          <dt class="anamnesis-dt">
            Condições
          </dt>
          <dd class="flex flex-wrap gap-1.5">
            <StatusBadge
              v-for="c in conditions"
              :key="c.value"
              :role="c.role"
              :label="c.label"
              size="sm"
            />
            <span
              v-if="!conditions.length"
              class="text-body text-muted"
            >Nenhuma registrada</span>
          </dd>
        </div>
        <div class="anamnesis-row">
          <dt class="anamnesis-dt">
            Medicamentos em uso
          </dt>
          <dd class="text-body text-default whitespace-pre-line break-words">
            {{ anamnesis.medications || '—' }}
          </dd>
        </div>
        <div class="anamnesis-row">
          <dt class="anamnesis-dt">
            Classificação ASA
          </dt>
          <dd class="text-body text-default">
            {{ asaText(anamnesis.asa_status) }}
          </dd>
        </div>
        <div class="anamnesis-row">
          <dt class="anamnesis-dt">
            Alertas rápidos
          </dt>
          <dd class="text-body text-default break-words">
            {{ anamnesis.clinical_alerts || '—' }}
          </dd>
        </div>
        <div class="anamnesis-row">
          <dt class="anamnesis-dt">
            Histórico médico
          </dt>
          <dd class="text-body-prose text-default whitespace-pre-line break-words">
            {{ anamnesis.notes || '—' }}
          </dd>
        </div>
      </dl>
      <p class="mt-3 text-caption text-muted">
        Atualizada em {{ formatDate(anamnesis.updated_at) }} por {{ anamnesis.updated_by_name }}<template v-if="!canEdit">
          · Só admin e dentista alteram a anamnese.
        </template>
      </p>
    </template>
  </UCard>
</template>

<style scoped>
.anamnesis-row {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 0;
}
@media (min-width: 640px) {
  .anamnesis-row { flex-direction: row; gap: 12px; }
  .anamnesis-dt { width: 10rem; flex-shrink: 0; padding-top: 2px; }
}
.anamnesis-dt {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-muted);
}
</style>
