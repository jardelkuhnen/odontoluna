<script setup lang="ts">
/**
 * AgendaGrid — grade de horários com uma coluna por dia (visão semanal) ou
 * por dentista (visão diária). Arrastar numa área vazia cria; arrastar o
 * bloco move (de horário e de coluna); a alça de baixo redimensiona.
 * Horários de parede no fuso da clínica, de 15 em 15 minutos.
 */
import type { Appointment, ClinicHour } from '~/types/api'
import type { AgendaColumn, GridBlock } from '~/composables/useAppointments'

const props = defineProps<{
  columns: AgendaColumn[]
  blocks: GridBlock[]
  hours: { start: number, end: number }
  /** Consulta destacada como conflito (409). */
  conflictId?: string | null
  /** Horário de funcionamento; o que fica fora dele é sombreado. */
  openHours?: ClinicHour[]
}>()

const emit = defineEmits<{
  create: [column: AgendaColumn, start: number, end: number]
  open: [appointment: Appointment]
  move: [appointment: Appointment, column: AgendaColumn, start: number, end: number]
  resize: [appointment: Appointment, end: number]
}>()

// Calendário em densidade compacta forçada (docs/design-system.md §7.3).
const SLOT_HEIGHT = 18
const PX_PER_MINUTE = SLOT_HEIGHT / SLOT_MINUTES
const CONFLICT_TINT = 'color-mix(in srgb, var(--color-danger-soft) 70%, transparent)'
// Abaixo disso o gesto é um clique, não um arraste.
const DRAG_THRESHOLD = 4

const gridStart = computed(() => props.hours.start * 60)
const gridEnd = computed(() => props.hours.end * 60)
const bodyHeight = computed(() => (gridEnd.value - gridStart.value) * PX_PER_MINUTE)
const hourLabels = computed(() =>
  Array.from({ length: props.hours.end - props.hours.start }, (_, i) => minutesToTime((props.hours.start + i) * 60))
)
const gridTemplate = computed(() => `56px repeat(${props.columns.length}, minmax(140px, 1fr))`)

const body = ref<HTMLElement | null>(null)

/** Trechos fora do horário de funcionamento, por coluna. */
const closedByColumn = computed(() => new Map(props.columns.map(c => [
  c.key,
  closedRanges(props.openHours ?? [], weekdayOf(c.date), gridStart.value, gridEnd.value).map(r => ({
    start: r.start,
    style: {
      top: `${(r.start - gridStart.value) * PX_PER_MINUTE}px`,
      height: `${(r.end - r.start) * PX_PER_MINUTE}px`
    }
  }))
])))

type Drag
  = | { kind: 'create', column: AgendaColumn, el: HTMLElement, anchor: number, current: number }
    | { kind: 'move' | 'resize', block: GridBlock, x: number, y: number, moved: boolean, column: AgendaColumn, start: number, end: number }

const drag = ref<Drag | null>(null)

/** Minutos do dia no ponto Y da coluna. */
function minutesAt(el: HTMLElement, clientY: number): number {
  const y = clientY - el.getBoundingClientRect().top
  return gridStart.value + Math.min(Math.max(y, 0), bodyHeight.value - 1) / PX_PER_MINUTE
}

function columnAt(clientX: number): AgendaColumn | null {
  const els = body.value?.querySelectorAll<HTMLElement>('[data-column]') ?? []
  for (const el of els) {
    const r = el.getBoundingClientRect()
    if (clientX >= r.left && clientX < r.right) return props.columns.find(c => c.key === el.dataset.column) ?? null
  }
  return null
}

function onColumnDown(column: AgendaColumn, e: PointerEvent) {
  if (e.button !== 0 || drag.value) return
  e.preventDefault()
  const el = e.currentTarget as HTMLElement
  const m = minutesAt(el, e.clientY)
  drag.value = { kind: 'create', column, el, anchor: m, current: m }
  listen()
}

function onBlockDown(block: GridBlock, kind: 'move' | 'resize', e: PointerEvent) {
  if (e.button !== 0) return
  e.preventDefault()
  e.stopPropagation()
  const column = props.columns.find(c => c.key === block.column)!
  drag.value = { kind, block, x: e.clientX, y: e.clientY, moved: false, column, start: block.start, end: block.end }
  listen()
}

function onPointerMove(e: PointerEvent) {
  const d = drag.value
  if (!d) return
  if (d.kind === 'create') {
    d.current = minutesAt(d.el, e.clientY)
    return
  }
  const dx = e.clientX - d.x
  const dy = e.clientY - d.y
  if (!d.moved && Math.hypot(dx, dy) < DRAG_THRESHOLD) return
  d.moved = true
  const delta = dy / PX_PER_MINUTE
  if (d.kind === 'resize') {
    d.end = resizedEnd(d.block, delta, gridEnd.value)
    return
  }
  d.start = movedStart(d.block, delta, gridStart.value, gridEnd.value)
  d.end = d.start + d.block.end - d.block.start
  d.column = columnAt(e.clientX) ?? d.column
}

function onPointerUp() {
  const d = drag.value
  unlisten()
  drag.value = null
  if (!d) return
  if (d.kind === 'create') {
    const r = createRange(d.anchor, d.current, gridEnd.value)
    emit('create', d.column, r.start, r.end)
    return
  }
  const a = d.block.appointment
  if (!d.moved) {
    emit('open', a)
  } else if (d.kind === 'resize') {
    if (d.end !== d.block.end) emit('resize', a, d.end)
  } else if (d.start !== d.block.start || d.column.key !== d.block.column) {
    emit('move', a, d.column, d.start, d.end)
  }
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    unlisten()
    drag.value = null
  }
}

function listen() {
  document.addEventListener('pointermove', onPointerMove)
  document.addEventListener('pointerup', onPointerUp)
  document.addEventListener('keydown', onKeydown)
}

function unlisten() {
  document.removeEventListener('pointermove', onPointerMove)
  document.removeEventListener('pointerup', onPointerUp)
  document.removeEventListener('keydown', onKeydown)
}

onBeforeUnmount(unlisten)

/** Prévia do bloco arrastado, que pode ter mudado de coluna e horário. */
function placed(b: GridBlock): GridBlock {
  const d = drag.value
  if (!d || d.kind === 'create' || d.block.appointment.id !== b.appointment.id || !d.moved) return b
  return { ...b, column: d.column.key, date: d.column.date, start: d.start, end: d.end }
}

const blocksByColumn = computed(() => {
  const map = new Map<string, GridBlock[]>()
  for (const b of props.blocks.map(placed)) {
    const list = map.get(b.column) ?? []
    list.push(b)
    map.set(b.column, list)
  }
  return map
})

// Lado a lado: calculado sem a prévia do arraste, para não recalcular a cada movimento.
const overlap = computed(() => {
  const out = new Map<string, { index: number, total: number }>()
  const byColumn = new Map<string, GridBlock[]>()
  for (const b of props.blocks) byColumn.set(b.column, [...(byColumn.get(b.column) ?? []), b])
  for (const list of byColumn.values()) {
    overlapLayout(list.map(b => ({ id: b.appointment.id, start: b.start, end: b.end })))
      .forEach((pos, id) => out.set(id, pos))
  }
  return out
})

function blockStyle(b: GridBlock): Record<string, string> {
  const dragging = drag.value?.kind !== 'create' && drag.value?.block.appointment.id === b.appointment.id
  const pos = dragging ? undefined : overlap.value.get(b.appointment.id)
  const total = pos?.total ?? 1
  const index = pos?.index ?? 0
  const color = blockColorStyle(b.color)
  // Conflito (docs/design-system.md §7.3): tinta de alerta sobre a cor do bloco.
  if (props.conflictId === b.appointment.id) {
    color.backgroundImage = `linear-gradient(${CONFLICT_TINT}, ${CONFLICT_TINT}), ${color.backgroundImage}`
  }
  return {
    top: `${(b.start - gridStart.value) * PX_PER_MINUTE}px`,
    height: `${Math.max(b.end - b.start, SLOT_MINUTES) * PX_PER_MINUTE}px`,
    left: `calc(${(index * 100) / total}% + 2px)`,
    width: `calc(${100 / total}% - 4px)`,
    ...color
  }
}

const createPreview = computed(() => {
  const d = drag.value
  if (d?.kind !== 'create') return null
  const r = createRange(d.anchor, d.current, gridEnd.value)
  return {
    column: d.column.key,
    label: `${minutesToTime(r.start)}–${minutesToTime(r.end)}`,
    style: {
      top: `${(r.start - gridStart.value) * PX_PER_MINUTE}px`,
      height: `${(r.end - r.start) * PX_PER_MINUTE}px`
    }
  }
})

function isDragging(b: GridBlock): boolean {
  const d = drag.value
  return !!d && d.kind !== 'create' && d.moved && d.block.appointment.id === b.appointment.id
}

function blockLabel(b: GridBlock): string {
  const a = b.appointment
  return `${a.patient_name}, ${minutesToTime(b.start)} a ${minutesToTime(b.end)}, ${a.room_name}, ${a.dentist_name}, ${STATUS_LABEL[a.status]}`
}
</script>

<template>
  <div class="overflow-auto ring-1 ring-[var(--color-border)] rounded-token-lg bg-surface">
    <div
      class="grid sticky top-0 z-30 bg-surface-muted border-b border-default"
      :style="{ gridTemplateColumns: gridTemplate }"
    >
      <div class="border-r border-subtle" />
      <div
        v-for="column in columns"
        :key="column.key"
        class="px-2 py-2 flex items-center justify-center gap-2 border-r border-subtle last:border-r-0 min-w-0"
        :class="column.today ? 'bg-[var(--color-primary-soft)] text-[var(--color-primary-soft-text)]' : 'text-default'"
      >
        <span
          v-if="column.color"
          class="w-2.5 h-2.5 rounded-full shrink-0"
          :style="{ backgroundColor: column.color }"
          aria-hidden="true"
        />
        <span class="text-ui truncate capitalize">{{ column.label }}</span>
      </div>
    </div>

    <div
      ref="body"
      class="grid select-none"
      :style="{ gridTemplateColumns: gridTemplate, height: `${bodyHeight}px` }"
    >
      <div class="relative border-r border-subtle">
        <span
          v-for="(label, i) in hourLabels"
          :key="label"
          class="absolute right-2 -translate-y-1/2 text-caption text-subtle tnum"
          :class="{ 'translate-y-0.5': i === 0 }"
          :style="{ top: `${i * 60 * PX_PER_MINUTE}px` }"
        >{{ label }}</span>
      </div>

      <div
        v-for="column in columns"
        :key="column.key"
        class="agenda-column relative border-r border-subtle last:border-r-0 cursor-cell"
        :class="{ 'bg-[var(--color-primary-soft)]/40': column.today }"
        :style="{ '--slot': `${SLOT_HEIGHT}px` }"
        :data-column="column.key"
        @pointerdown="onColumnDown(column, $event)"
      >
        <div
          v-for="r in closedByColumn.get(column.key)"
          :key="r.start"
          class="closed-shade absolute inset-x-0 pointer-events-none"
          :style="r.style"
          data-closed
          aria-hidden="true"
        />

        <div
          v-if="createPreview?.column === column.key"
          class="absolute inset-x-1 z-20 rounded-token-sm border-2 border-dashed border-[var(--color-primary)] bg-[var(--color-primary-soft)] pointer-events-none p-1"
          :style="createPreview.style"
        >
          <span class="text-xs font-medium text-[var(--color-primary-soft-text)] tnum leading-none">
            {{ createPreview.label }}
          </span>
        </div>

        <div
          v-for="b in blocksByColumn.get(column.key) ?? []"
          :key="b.appointment.id"
          role="button"
          tabindex="0"
          :aria-label="blockLabel(b)"
          :data-appointment="b.appointment.id"
          class="group absolute overflow-hidden rounded-token-sm bg-surface border-l-[3px] ring-1"
          :class="[
            isFinalStatus(b.appointment.status) ? 'cursor-pointer opacity-70' : 'cursor-grab',
            isDragging(b)
              ? 'z-20 cursor-grabbing border-dashed ring-2 ring-[var(--color-primary)] opacity-90'
              : 'z-10 hover:ring-[var(--color-border-strong)]',
            conflictId === b.appointment.id
              ? 'ring-[var(--color-danger-accent)]'
              : 'ring-[var(--color-border)]'
          ]"
          :style="blockStyle(b)"
          @pointerdown="isFinalStatus(b.appointment.status) ? $event.stopPropagation() : onBlockDown(b, 'move', $event)"
          @click.stop="isFinalStatus(b.appointment.status) && emit('open', b.appointment)"
          @keydown.enter.prevent="emit('open', b.appointment)"
          @keydown.space.prevent="emit('open', b.appointment)"
        >
          <AppointmentBlock
            :block="b"
            :detail="b.detail"
          />
          <UIcon
            v-if="conflictId === b.appointment.id"
            name="i-lucide-triangle-alert"
            class="absolute top-0.5 right-0.5 w-3.5 h-3.5 text-[var(--color-danger-accent)]"
            aria-label="Conflito de horário"
          />
          <div
            v-if="!isFinalStatus(b.appointment.status)"
            class="absolute inset-x-0 bottom-0 h-1.5 cursor-ns-resize opacity-0 group-hover:opacity-100 hover:bg-[var(--color-border)]"
            aria-hidden="true"
            data-resize
            @pointerdown="onBlockDown(b, 'resize', $event)"
          />
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* Linha fraca a cada 15 min e mais forte a cada hora (docs/design-system.md §7.3). */
.agenda-column {
  background-image:
    linear-gradient(var(--color-border) 1px, transparent 1px),
    linear-gradient(var(--color-border-subtle) 1px, transparent 1px);
  background-size: 100% calc(var(--slot) * 4), 100% var(--slot);
}

/* Fora do horário: tom neutro quente por cima das linhas da grade, sem esconder os blocos. */
.closed-shade {
  background-color: color-mix(in srgb, var(--color-surface-muted) 80%, transparent);
}
</style>
