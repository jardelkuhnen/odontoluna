<script setup lang="ts">
/**
 * Painel de medição da vista 3D em aparelho real (O3D-10). Só aparece com
 * `?perf=1` na URL. Mostra as quatro metas, roda o giro e o teste de contexto
 * perdido e copia a linha da tabela de medidas do PR.
 */
import { REPORT_HEADER, TARGETS, reportRow, seconds, verdicts } from '~/utils/odontogram3d/perf'
import type { PerfReport, Verdict } from '~/utils/odontogram3d/perf'
import type { DeviceInfo } from '~/utils/odontogram3d/gl/viewer'

const props = defineProps<{
  report: PerfReport
  device: DeviceInfo | null
  busy: 'spin' | 'context' | null
}>()

defineEmits<{ spin: [], context: [] }>()

const name = ref('')
const copied = ref(false)

const verdict = computed(() => verdicts(props.report))
const BADGE: Record<Verdict, { label: string, color: 'success' | 'error' | 'neutral' }> = {
  ok: { label: 'Dentro da meta', color: 'success' },
  miss: { label: 'Fora da meta', color: 'error' },
  pending: { label: 'Sem medida', color: 'neutral' }
}

const rows = computed(() => {
  const r = props.report
  return [
    { key: 'teeth', label: 'Dentes na tela', value: seconds(r.teethMs), target: `até ${seconds(TARGETS.teethMs)}` },
    {
      key: 'bone',
      label: 'Osso pronto',
      value: seconds(r.boneMs) + (r.boneBuildMs === null ? '' : ` (malha ${seconds(r.boneBuildMs)})`),
      target: `até ${seconds(TARGETS.boneMs)}`
    },
    {
      key: 'spin',
      label: 'Girar o modelo',
      value: r.spin ? `${r.spin.fps.toFixed(0)} q/s · p95 ${r.spin.p95Ms.toFixed(0)} ms` : '—',
      target: `${TARGETS.fps} q/s ou mais`
    },
    {
      key: 'recovery',
      label: 'Contexto perdido',
      value: r.recovery ? (r.recovery.ms === null ? 'não voltou' : `voltou em ${r.recovery.ms.toFixed(0)} ms`) : '—',
      target: 'volta sozinho'
    }
  ] as const
})

const line = computed(() => reportRow(name.value, props.report))

async function copy() {
  const text = `${REPORT_HEADER}\n${line.value}`
  try {
    await navigator.clipboard.writeText(text)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 2000)
  } catch {
    // Sem permissão de área de transferência: o texto fica visível abaixo para copiar à mão.
    copied.value = false
  }
}
</script>

<template>
  <section
    class="flex flex-col gap-3 rounded-token-md border border-default p-3"
    aria-label="Medição de desempenho"
    data-testid="perf-panel"
  >
    <h3 class="text-body font-semibold">
      Medição em aparelho
    </h3>

    <dl class="flex flex-col gap-2">
      <div
        v-for="row in rows"
        :key="row.key"
        class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1"
      >
        <dt class="text-caption text-muted">
          {{ row.label }} <span class="text-subtle">({{ row.target }})</span>
        </dt>
        <dd class="flex items-center gap-2 text-body tnum">
          <span :data-testid="`perf-${row.key}`">{{ row.value }}</span>
          <UBadge
            :color="BADGE[verdict[row.key]].color"
            variant="soft"
            size="sm"
          >
            {{ BADGE[verdict[row.key]].label }}
          </UBadge>
        </dd>
      </div>
    </dl>

    <div class="flex flex-wrap gap-2">
      <UButton
        label="Medir giro (3 s)"
        color="neutral"
        variant="outline"
        size="sm"
        :loading="busy === 'spin'"
        :disabled="busy !== null"
        data-testid="perf-run-spin"
        @click="$emit('spin')"
      />
      <UButton
        label="Simular perda do contexto"
        color="neutral"
        variant="outline"
        size="sm"
        :loading="busy === 'context'"
        :disabled="busy !== null"
        data-testid="perf-run-context"
        @click="$emit('context')"
      />
    </div>

    <label class="flex flex-col gap-1">
      <span class="text-caption text-muted">Aparelho (para a tabela do PR)</span>
      <UInput
        v-model="name"
        placeholder="Ex.: Galaxy A54, Chrome"
        size="sm"
        data-testid="perf-name"
      />
    </label>

    <div class="flex items-start justify-between gap-2">
      <code
        class="text-caption text-muted break-all"
        data-testid="perf-line"
      >{{ line }}</code>
      <UButton
        :label="copied ? 'Copiado' : 'Copiar'"
        icon="i-lucide-copy"
        color="neutral"
        variant="outline"
        size="sm"
        data-testid="perf-copy"
        @click="copy"
      />
    </div>

    <p
      v-if="device"
      class="text-caption text-subtle break-words"
      data-testid="perf-device"
    >
      {{ device.gpu }} · WebGL {{ device.webgl }} · densidade {{ device.dpr }} · canvas {{ device.canvas }}
      <template v-if="device.cores">
        · {{ device.cores }} núcleos
      </template>
      <br>{{ device.userAgent }}
    </p>
  </section>
</template>
