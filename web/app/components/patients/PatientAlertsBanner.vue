<script setup lang="ts">
/**
 * Alerta clínico do paciente (design-system §2.4 e §7.1): uma faixa por
 * severidade, sempre ícone + texto + cor. Crítico (alergias,
 * contraindicações, ASA III/IV, alertas rápidos) em danger com borda; atenção
 * (gestação, diabetes, hipertensão, ASA II) em warning. Sem anamnese ou sem
 * alerta, uma linha discreta diz qual dos dois casos é.
 */
import type { Anamnesis } from '~/types/api'

interface Props {
  /** undefined: carregando (não mostra nada); null: anamnese não preenchida. */
  anamnesis: Anamnesis | null | undefined
  /** Versão da consulta: título e chips na mesma linha. */
  compact?: boolean
  /** Mostra "Preencher" quando não há anamnese (admin e dentista). */
  canEdit?: boolean
  /** Destino do "Ver anamnese"; sem ele, o link vira botão que emite `open`. */
  to?: string
  /** Sem o "Ver anamnese" (prévia dentro do formulário da anamnese). */
  noLink?: boolean
}

const props = withDefaults(defineProps<Props>(), { compact: false, canEdit: false, to: undefined, noLink: false })

const emit = defineEmits<{
  /** "Ver anamnese" sem `to`. */
  'open': []
  /** "Preencher" (anamnese não preenchida). */
  'edit': []
  /** Clique no link com `to`, para o pai confirmar alterações não salvas. */
  'link-click': [event: MouseEvent]
}>()

const alerts = computed(() => props.anamnesis ? patientAlerts(props.anamnesis) : null)
// No celular, a versão completa leva o link para a linha de baixo (protótipo).
const linkPlacement = computed(() => props.compact ? '' : 'basis-full sm:basis-auto pl-8 sm:pl-0')
const isClear = computed(() => !!alerts.value && !alerts.value.danger && !alerts.value.warning)
</script>

<template>
  <div
    v-if="anamnesis !== undefined"
    class="flex flex-col gap-1.5"
    data-testid="patient-alerts"
  >
    <div
      v-if="anamnesis === null"
      class="alert-surface-info rounded-token-md flex flex-wrap items-center gap-x-2.5 gap-y-1 px-3 py-1.5 text-ui"
      data-testid="alerts-empty"
    >
      <UIcon
        name="i-lucide-info"
        class="w-4 h-4 shrink-0 text-[var(--color-info-accent)]"
        aria-hidden="true"
      />
      <span class="flex-1 min-w-0">Anamnese não preenchida. Pergunte sobre alergias e medicamentos antes do atendimento.</span>
      <button
        v-if="canEdit"
        type="button"
        class="alert-link"
        @click="emit('edit')"
      >
        Preencher
      </button>
    </div>

    <div
      v-else-if="isClear"
      class="alert-surface-neutral rounded-token-md flex items-center gap-2.5 px-3 py-1.5 text-ui"
      data-testid="alerts-clear"
    >
      <UIcon
        name="i-lucide-check"
        class="w-4 h-4 shrink-0"
        aria-hidden="true"
      />
      <span class="min-w-0">
        Sem alertas clínicos · anamnese atualizada em {{ formatDate(anamnesis.updated_at) }} por {{ anamnesis.updated_by_name }}
      </span>
    </div>

    <template v-else-if="alerts">
      <div
        v-if="alerts.danger"
        class="alert-surface-danger alert-strong rounded-token-md flex flex-wrap sm:flex-nowrap items-start gap-x-3"
        :class="compact ? 'px-3.5 py-2.5' : 'px-4 py-3'"
        role="alert"
        data-testid="alerts-danger"
      >
        <UIcon
          name="i-lucide-triangle-alert"
          class="shrink-0 mt-px text-[var(--color-danger-accent)]"
          :class="compact ? 'w-[18px] h-[18px]' : 'w-5 h-5'"
          aria-hidden="true"
        />
        <div
          class="flex-1 min-w-0 flex gap-1.5"
          :class="compact ? 'flex-wrap items-center' : 'flex-col'"
        >
          <span class="text-ui font-semibold">{{ alerts.danger.title }}</span>
          <span
            v-if="alerts.danger.chips.length"
            class="flex flex-wrap gap-1.5"
          >
            <span
              v-for="c in alerts.danger.chips"
              :key="c"
              class="alert-chip"
            >{{ c }}</span>
          </span>
          <span
            v-if="alerts.danger.quick && !compact"
            class="text-body"
          >Alerta: {{ alerts.danger.quick }}</span>
        </div>
        <template v-if="noLink" />
        <NuxtLink
          v-else-if="to"
          :to="to"
          class="alert-link self-center"
          :class="linkPlacement"
          @click="emit('link-click', $event)"
        >
          Ver anamnese
        </NuxtLink>
        <button
          v-else
          type="button"
          class="alert-link self-center"
          :class="linkPlacement"
          @click="emit('open')"
        >
          Ver anamnese
        </button>
      </div>

      <div
        v-if="alerts.warning"
        class="alert-surface-warning rounded-token-md flex flex-wrap items-center gap-2"
        :class="compact ? 'px-3.5 py-1.5' : 'px-4 py-2'"
        role="status"
        data-testid="alerts-warning"
      >
        <UIcon
          name="i-lucide-circle-alert"
          class="w-4 h-4 shrink-0 text-[var(--color-warning-accent)]"
          aria-hidden="true"
        />
        <span class="text-ui font-semibold">Atenção:</span>
        <span
          v-for="c in alerts.warning.chips"
          :key="c"
          class="alert-chip"
        >{{ c }}</span>
        <template v-if="!alerts.danger && !noLink">
          <NuxtLink
            v-if="to"
            :to="to"
            class="alert-link ml-auto"
            @click="emit('link-click', $event)"
          >
            Ver anamnese
          </NuxtLink>
          <button
            v-else
            type="button"
            class="alert-link ml-auto"
            @click="emit('open')"
          >
            Ver anamnese
          </button>
        </template>
      </div>

      <p
        v-if="compact && alerts.danger?.quick"
        class="text-caption text-[var(--color-danger-text)] pl-[17px]"
      >
        Alerta: {{ alerts.danger.quick }}
      </p>
    </template>
  </div>
</template>

<style scoped>
.alert-strong {
  box-shadow: inset 0 0 0 1px var(--color-danger-accent);
}
.alert-surface-neutral {
  background-color: var(--color-surface-muted);
  color: var(--color-text-muted);
  border-left: 3px solid var(--color-border-strong);
}
.alert-chip {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.5;
  background-color: color-mix(in srgb, var(--color-surface) 65%, transparent);
}
.alert-link {
  font-size: 13px;
  font-weight: 600;
  color: inherit;
  text-decoration: underline;
  text-underline-offset: 2px;
  white-space: nowrap;
  min-height: 32px;
  display: inline-flex;
  align-items: center;
  border-radius: var(--radius-xs);
}
.alert-link:focus-visible {
  outline: 2px solid var(--color-primary);
  outline-offset: 2px;
}
@media (max-width: 1023px) {
  .alert-link { min-height: 44px; }
}
</style>
