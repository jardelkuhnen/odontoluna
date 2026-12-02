<script setup lang="ts">
/**
 * Painel do dente selecionado: estado, faces, ortodontia, marcações atuais e
 * linha do tempo. Só apresenta e emite; quem grava é `PatientOdontogram`.
 * Sem `canEdit` (recepção) mostra marcações e histórico, sem controles.
 */
import type {
  OdontogramEvent, OdontogramKind, OdontogramMark, OdontogramStatus, OdontogramSurface
} from '~/types/api'

const props = defineProps<{
  tooth: number
  marks: OdontogramMark[]
  events: OdontogramEvent[]
  canEdit: boolean
  busy: boolean
  /** Face tocada na arcada: o botão dela fica em destaque. */
  focusSurface?: OdontogramSurface | null
}>()

const emit = defineEmits<{
  set: [change: { surface: OdontogramSurface | null, kind: OdontogramKind, status: OdontogramStatus }]
  remove: [mark: OdontogramMark]
  /** "Marcar como realizado": planejada → existente, mesma face e tipo. */
  perform: [mark: OdontogramMark]
  close: []
}>()

/** Situação das marcações novas. */
const status = ref<OdontogramStatus>('existing')
/** Tipo das marcações de face. */
const surfaceKind = ref<OdontogramKind>('restoration')

const own = computed(() => marksOfTooth(props.marks, props.tooth))
const state = computed(() => toothState(props.marks, props.tooth))
const ortho = computed(() => toothOrtho(props.marks, props.tooth))
const absent = computed(() => isToothAbsent(props.marks, props.tooth))
const absentAllowed = computed(() => canMarkAbsent(props.marks, props.tooth))

const STATUS_OPTIONS = [
  { value: 'existing', label: 'Existente' },
  { value: 'planned', label: 'Planejado' }
]
const SURFACE_KIND_OPTIONS = SURFACE_KINDS.map(k => ({ value: k, label: KIND_LABELS[k] }))

function setState(kind: OdontogramKind | null) {
  if (kind === null) {
    if (state.value) emit('remove', state.value)
    return
  }
  emit('set', { surface: null, kind, status: status.value })
}

function setOrtho(kind: OdontogramKind | null) {
  if (kind === null) {
    if (ortho.value) emit('remove', ortho.value)
    return
  }
  emit('set', { surface: null, kind, status: status.value })
}

function authorOf(e: OdontogramEvent): string {
  return e.author_name ?? 'Autor removido'
}
</script>

<template>
  <section
    class="space-y-4"
    :aria-label="`Dente ${tooth}`"
    data-testid="tooth-panel"
  >
    <div class="flex items-center justify-between gap-3">
      <h3 class="text-h1 text-default">
        Dente {{ tooth }}
        <span
          v-if="isDeciduous(tooth)"
          class="text-caption text-muted"
        >decíduo</span>
      </h3>
      <UButton
        variant="ghost"
        color="neutral"
        icon="i-lucide-x"
        size="sm"
        aria-label="Fechar painel do dente"
        @click="emit('close')"
      />
    </div>

    <template v-if="canEdit">
      <div class="space-y-1.5">
        <h4 class="text-caption uppercase tracking-wide text-subtle">
          Situação da nova marcação
        </h4>
        <SegmentedControl
          v-model="status"
          :options="STATUS_OPTIONS"
          size="md"
        />
      </div>

      <div class="space-y-1.5">
        <h4 class="text-caption uppercase tracking-wide text-subtle">
          Estado do dente
        </h4>
        <div class="flex flex-wrap gap-2">
          <UButton
            :variant="state ? 'outline' : 'soft'"
            color="neutral"
            class="min-h-11"
            :disabled="busy"
            data-testid="state-present"
            @click="setState(null)"
          >
            Presente
          </UButton>
          <UButton
            v-for="kind in STATE_KINDS"
            :key="kind"
            :variant="state?.kind === kind ? 'soft' : 'outline'"
            :color="state?.kind === kind ? 'primary' : 'neutral'"
            class="min-h-11"
            :disabled="busy || (kind === 'absent' && !absentAllowed)"
            :title="kind === 'absent' && !absentAllowed ? 'Remova as marcações de face e a ortodontia antes' : undefined"
            :data-testid="`state-${kind}`"
            @click="setState(kind)"
          >
            {{ KIND_LABELS[kind] }}
          </UButton>
        </div>
      </div>

      <div class="space-y-1.5">
        <h4 class="text-caption uppercase tracking-wide text-subtle">
          Faces
        </h4>
        <SegmentedControl
          v-model="surfaceKind"
          :options="SURFACE_KIND_OPTIONS"
          size="md"
        />
        <div class="flex flex-wrap gap-2 pt-1">
          <UButton
            v-for="surface in SURFACES"
            :key="surface"
            :variant="surface === props.focusSurface ? 'soft' : 'outline'"
            :color="surface === props.focusSurface ? 'primary' : 'neutral'"
            class="min-h-11"
            :disabled="busy || absent"
            :aria-pressed="surface === props.focusSurface"
            :data-testid="`face-${surface}`"
            @click="emit('set', { surface, kind: surfaceKind, status })"
          >
            {{ surfaceLabel(tooth, surface) }}
          </UButton>
        </div>
        <p
          v-if="absent"
          class="text-caption text-muted"
        >
          Dente ausente não aceita marcação de face nem ortodontia.
        </p>
      </div>

      <div class="space-y-1.5">
        <h4 class="text-caption uppercase tracking-wide text-subtle">
          Ortodontia
        </h4>
        <div class="flex flex-wrap gap-2">
          <UButton
            :variant="ortho ? 'outline' : 'soft'"
            color="neutral"
            class="min-h-11"
            :disabled="busy || absent"
            data-testid="ortho-none"
            @click="setOrtho(null)"
          >
            Sem aparelho
          </UButton>
          <UButton
            v-for="kind in ORTHO_KINDS"
            :key="kind"
            :variant="ortho?.kind === kind ? 'soft' : 'outline'"
            :color="ortho?.kind === kind ? 'primary' : 'neutral'"
            class="min-h-11"
            :disabled="busy || absent"
            :data-testid="`ortho-${kind}`"
            @click="setOrtho(kind)"
          >
            {{ KIND_LABELS[kind] }}
          </UButton>
        </div>
      </div>
    </template>

    <div class="space-y-1.5">
      <h4 class="text-caption uppercase tracking-wide text-subtle">
        Marcações atuais
      </h4>
      <ul
        v-if="own.length"
        class="divide-y divide-[var(--color-border-subtle)]"
        data-testid="tooth-marks"
      >
        <li
          v-for="m in own"
          :key="m.id"
          class="flex flex-wrap items-center gap-2 py-1.5"
        >
          <OdontogramGlyph
            :kind="m.kind"
            :status="m.status"
            class="size-5 shrink-0"
          />
          <span class="text-body text-default">{{ markLabel(m) }}</span>
          <span
            class="text-caption"
            :style="{ color: statusColor(m.status) }"
          >{{ STATUS_LABELS[m.status] }}</span>
          <span
            v-if="canEdit"
            class="ml-auto flex items-center gap-1"
          >
            <UButton
              v-if="m.status === 'planned'"
              variant="soft"
              color="primary"
              size="xs"
              icon="i-lucide-check"
              :disabled="busy"
              :aria-label="`Marcar ${markLabel(m)} como realizado`"
              data-testid="mark-perform"
              @click="emit('perform', m)"
            >
              Marcar como realizado
            </UButton>
            <UButton
              variant="ghost"
              color="error"
              size="xs"
              icon="i-lucide-trash-2"
              :aria-label="`Remover ${markLabel(m)}`"
              :disabled="busy"
              @click="emit('remove', m)"
            />
          </span>
        </li>
      </ul>
      <p
        v-else
        class="text-body text-muted"
      >
        Dente presente, sem marcações.
      </p>
    </div>

    <div class="space-y-1.5">
      <h4 class="text-caption uppercase tracking-wide text-subtle">
        Linha do tempo
      </h4>
      <ol
        v-if="events.length"
        class="space-y-2"
        data-testid="tooth-timeline"
      >
        <li
          v-for="e in events"
          :key="e.id"
          class="text-body"
        >
          <span class="text-default">{{ markLabel(e) }}</span>
          <span class="text-muted"> · {{ eventChange(e) }}</span>
          <div class="text-caption text-muted tabular-nums">
            {{ formatDateTime(e.created_at) }} · {{ authorOf(e) }}<template v-if="e.appointment_id">
              · na consulta
            </template>
          </div>
        </li>
      </ol>
      <p
        v-else
        class="text-body text-muted"
      >
        Nenhuma alteração registrada neste dente.
      </p>
    </div>
  </section>
</template>
