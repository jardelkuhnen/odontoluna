<script setup lang="ts">
// PROTÓTIPO JBK-136 (descartável, NÃO MESCLAR): heatmap "Por horário" em Relatórios.
// Dados fictícios e fixos de `utils/prototypes/jbk136Heatmap.ts`; nenhuma chamada de API.
// Só existe em desenvolvimento, como a vitrine do design system.
import type { ChartStateName } from '~/utils/charts'
import { DAYS_LONG, HEATMAP_TABLE, busiest, dayAverages, emptiest } from '~/utils/prototypes/jbk136Heatmap'
import type { Slot } from '~/utils/prototypes/jbk136Heatmap'

if (!import.meta.dev) {
  throw createError({ statusCode: 404, statusMessage: 'Página não encontrada', fatal: true })
}

definePageMeta({ public: true })
useSeoMeta({ title: 'Protótipo heatmap JBK-136 · OdontoLuna' })

const route = useRoute()
const router = useRouter()

/** Estado da página na URL (`?view=week&state=empty&table=1`), para capturar cada visão. */
function queryRef<T extends string>(key: string, fallback: T, allowed: readonly T[]) {
  return computed<T>({
    get: () => {
      const raw = route.query[key]
      return (allowed as readonly string[]).includes(raw as string) ? raw as T : fallback
    },
    set: (value) => {
      router.replace({ query: { ...route.query, [key]: value === fallback ? undefined : value } })
    }
  })
}

const view = queryRef('view', 'hour', ['week', 'room', 'hour'] as const)
const state = queryRef<ChartStateName>('state', 'data', ['data', 'loading', 'empty'] as const)
const tableOn = queryRef('table', '0', ['0', '1'] as const)
const showTable = computed(() => tableOn.value === '1' && state.value === 'data' && view.value === 'hour')

const stateOptions = [
  { value: 'data', label: 'Com dados' },
  { value: 'loading', label: 'Carregando' },
  { value: 'empty', label: 'Vazio' }
]

const free = emptiest(3)
const full = busiest(3)
const averages = dayAverages()
const dayRank = DAYS_LONG.map((name, i) => ({ name, pct: averages[i]! })).sort((a, b) => b.pct - a.pct)

function slotText(s: Slot): string {
  return `${DAYS_LONG[s.day]}, ${s.hour}`
}
</script>

<template>
  <div class="space-y-6 max-w-6xl">
    <div
      class="flex gap-3 rounded-token-lg border border-[var(--color-warning-accent)] bg-[var(--color-warning-soft)] border-l-[3px] p-4"
      role="note"
    >
      <UIcon
        name="i-lucide-flask-conical"
        class="w-5 h-5 shrink-0 mt-0.5 text-[var(--color-warning-accent)]"
      />
      <div class="text-body text-[var(--color-warning-text)]">
        <p class="font-semibold">
          Protótipo da JBK-136 (heatmap) · não mesclar
        </p>
        <p>
          Todos os números são fictícios e fixos; não há API, endpoint nem migration. Fora do menu, só em desenvolvimento.
        </p>
      </div>
    </div>

    <PageHeader
      title="Ocupação por horário"
      subtitle="Como ficaria a visão “Por horário” dentro de Relatórios."
    />

    <!-- Explicação em linguagem simples -->
    <section
      class="rounded-token-lg border border-[var(--color-info-accent)] bg-[var(--color-info-soft)] border-l-[3px] p-4"
      aria-labelledby="what"
    >
      <div class="flex gap-3">
        <UIcon
          name="i-lucide-info"
          class="w-5 h-5 shrink-0 mt-0.5 text-[var(--color-info-accent)]"
        />
        <div class="text-body text-[var(--color-info-text)] space-y-2">
          <h2
            id="what"
            class="text-h3"
          >
            O que é um heatmap?
          </h2>
          <p>
            É um <strong>quadro de horários pintado</strong>: cada linha é uma hora do dia, cada coluna é um dia da semana.
            Quanto <strong>mais escura</strong> a célula, mais <strong>ocupado</strong> esse horário costuma estar.
            O número dentro dela é a porcentagem, a média das últimas 4 semanas.
          </p>
          <p>
            <strong>Para que serve:</strong> ver de relance <em>onde a agenda fica vazia</em> (células claras, boas para encaixes e retornos)
            e <em>onde fica lotada</em> (células escuras). As barras da ocupação mostram se o total sobe ou cai; o heatmap mostra
            <em>em qual dia e hora</em> isso acontece.
          </p>
          <p>
            <strong>Exemplo desta tela:</strong> terça às 10h está 100% ocupada, e sexta às 17h só 25%.
            Passe o mouse (ou toque) em uma célula para ver o detalhe.
          </p>
        </div>
      </div>
    </section>

    <div class="flex flex-wrap items-center gap-x-6 gap-y-3">
      <div class="flex items-center gap-2">
        <span class="text-caption text-muted">Estado</span>
        <SegmentedControl
          v-model="state"
          :options="stateOptions"
        />
      </div>
      <UButton
        :icon="showTable ? 'i-lucide-chart-column' : 'i-lucide-table'"
        :disabled="state !== 'data' || view !== 'hour'"
        :aria-pressed="showTable"
        @click="tableOn = tableOn === '1' ? '0' : '1'"
      >
        {{ showTable ? 'Ver gráfico' : 'Ver como tabela' }}
      </UButton>
    </div>

    <!-- Como ficaria dentro de Relatórios -->
    <SectionCard
      icon="i-lucide-calendar-check"
      title="Ocupação da agenda"
    >
      <template #subtitle>
        Horas com consulta não cancelada ÷ horas de funcionamento das salas
      </template>

      <SegmentedControl
        v-model="view"
        class="mb-5"
        :options="[
          { value: 'week', label: 'Por semana' },
          { value: 'room', label: 'Por sala' },
          { value: 'hour', label: 'Por horário', icon: 'i-lucide-grid-3x3' }
        ]"
      />

      <p
        v-if="view !== 'hour'"
        class="text-body text-muted py-8 text-center"
      >
        “{{ view === 'week' ? 'Por semana' : 'Por sala' }}” já existe em Relatórios. A novidade é a aba “Por horário”.
      </p>

      <ChartState
        v-else
        :state="state"
        :height="300"
        empty-title="Agenda sem horários"
        empty-description="Cadastre o horário de funcionamento e as salas para ver o mapa de ocupação."
      >
        <ChartDataTable
          :table="HEATMAP_TABLE"
          :visible="showTable"
        />
        <div
          v-show="!showTable"
          class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_18rem]"
        >
          <ProtoHeatmap />

          <aside
            class="space-y-5 lg:border-l lg:border-subtle lg:pl-6"
            aria-label="Leitura rápida"
          >
            <h3 class="text-h3 text-default">
              Leitura rápida
            </h3>
            <div>
              <h4 class="text-caption font-semibold text-muted mb-1.5">
                Mais vazios (bons para encaixes)
              </h4>
              <ul class="space-y-1 text-body">
                <li
                  v-for="s in free"
                  :key="s.day + s.hour"
                  class="flex items-baseline justify-between gap-3"
                >
                  <span class="first-letter:uppercase">{{ slotText(s) }}</span>
                  <span class="tnum text-muted">{{ s.pct }}%</span>
                </li>
              </ul>
            </div>
            <div>
              <h4 class="text-caption font-semibold text-muted mb-1.5">
                Mais cheios
              </h4>
              <ul class="space-y-1 text-body">
                <li
                  v-for="s in full"
                  :key="s.day + s.hour"
                  class="flex items-baseline justify-between gap-3"
                >
                  <span class="first-letter:uppercase">{{ slotText(s) }}</span>
                  <span class="tnum text-muted">{{ s.pct }}%</span>
                </li>
              </ul>
            </div>
            <div>
              <h4 class="text-caption font-semibold text-muted mb-1.5">
                Dia mais e menos cheio
              </h4>
              <p class="text-body">
                <span class="first-letter:uppercase inline-block">{{ dayRank[0]!.name }}</span>
                <span class="tnum text-muted"> ({{ dayRank[0]!.pct }}%)</span> e
                <span>{{ dayRank.at(-1)!.name }}</span>
                <span class="tnum text-muted"> ({{ dayRank.at(-1)!.pct }}%)</span>.
              </p>
            </div>
          </aside>
        </div>
      </ChartState>
    </SectionCard>
  </div>
</template>
