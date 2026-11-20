<script setup lang="ts">
// PROTÓTIPO JBK-136 (descartável, NÃO MESCLAR). Sugestão de UI para gráficos de receita e
// ocupação. Dados fictícios e fixos de `utils/prototypes/jbk136.ts`; nenhuma chamada de API.
// Só existe em desenvolvimento, como a vitrine do design system.
import type { ChartState } from '~/utils/prototypes/jbk136'
import {
  HEATMAP_DAYS,
  HEATMAP_HOURS,
  OCCUPANCY_PREVIOUS_SAME_PERIOD_PCT,
  OCCUPANCY_ROOMS,
  OCCUPANCY_WEEKS,
  REVENUE_MONTHS,
  REVENUE_PREVIOUS_SAME_PERIOD_CENTS,
  deltaPercent,
  formatPct,
  occupancyPct
} from '~/utils/prototypes/jbk136'

if (!import.meta.dev) {
  throw createError({ statusCode: 404, statusMessage: 'Página não encontrada', fatal: true })
}

definePageMeta({ public: true })
useSeoMeta({ title: 'Protótipo JBK-136 · OdontoLuna' })

const route = useRoute()
const router = useRouter()

/** Estado da página na URL (`?v=a&state=loading&table=1`), para capturar cada variação. */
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

const variant = queryRef('v', 'a', ['a', 'b', 'c'] as const)
const state = queryRef<ChartState>('state', 'data', ['data', 'loading', 'empty'] as const)
const tableOn = queryRef('table', '0', ['0', '1'] as const)
const showTable = computed(() => tableOn.value === '1' && state.value === 'data')
const period = queryRef('period', '12', ['6', '12'] as const)
const occView = queryRef('occ', 'week', ['week', 'room'] as const)
const role = queryRef('role', 'admin', ['admin', 'dentist', 'reception'] as const)

const variantOptions = [
  { value: 'a', label: 'A · Início', icon: 'i-lucide-house' },
  { value: 'b', label: 'B · Relatórios', icon: 'i-lucide-chart-column' },
  { value: 'c', label: 'C · Ocupação', icon: 'i-lucide-grid-3x3' }
]
const stateOptions = [
  { value: 'data', label: 'Com dados' },
  { value: 'loading', label: 'Carregando' },
  { value: 'empty', label: 'Vazio' }
]

// ── Dados derivados ────────────────────────────────────────────────────────
const months = computed(() => period.value === '6' ? REVENUE_MONTHS.slice(-6) : REVENUE_MONTHS)
const currentMonth = REVENUE_MONTHS.at(-1)!
const revenueDelta = deltaPercent(currentMonth.netCents, REVENUE_PREVIOUS_SAME_PERIOD_CENTS)

const currentWeek = OCCUPANCY_WEEKS.at(-1)!
const currentWeekPct = occupancyPct(currentWeek.bookedHours, currentWeek.capacityHours)
const occupancyDeltaPp = currentWeekPct - OCCUPANCY_PREVIOUS_SAME_PERIOD_PCT

const revenueTable = computed(() => ({
  caption: `Receita por mês, últimos ${months.value.length} meses. Valores em reais, líquidos de estorno, por data de recebimento.`,
  columns: [
    { key: 'month', label: 'Mês' },
    { key: 'gross', label: 'Recebido', numeric: true },
    { key: 'refund', label: 'Estornos', numeric: true },
    { key: 'net', label: 'Receita líquida', numeric: true },
    { key: 'delta', label: 'Variação vs. mês anterior', numeric: true }
  ],
  rows: months.value.map((m, i) => {
    const prev = months.value[i - 1]
    const d = prev && !m.partial ? deltaPercent(m.netCents, prev.netCents) : null
    return {
      month: m.label,
      gross: formatMoney(m.grossCents),
      refund: formatMoney(-m.refundCents),
      net: formatMoney(m.netCents),
      delta: m.partial ? 'em andamento' : d == null ? '—' : `${d > 0 ? '+' : d < 0 ? '−' : ''}${Math.abs(d).toFixed(1).replace('.', ',')}%`
    }
  })
}))

const weeksTable = {
  caption: 'Ocupação da agenda por semana. Horas com consulta não cancelada sobre as horas de funcionamento de todas as salas.',
  columns: [
    { key: 'week', label: 'Semana' },
    { key: 'booked', label: 'Horas ocupadas', numeric: true },
    { key: 'free', label: 'Horas livres', numeric: true },
    { key: 'capacity', label: 'Capacidade', numeric: true },
    { key: 'pct', label: 'Ocupação', numeric: true }
  ],
  rows: OCCUPANCY_WEEKS.map(w => ({
    week: w.label,
    booked: `${w.bookedHours} h`,
    free: `${w.capacityHours - w.bookedHours} h`,
    capacity: `${w.capacityHours} h`,
    pct: formatPct(occupancyPct(w.bookedHours, w.capacityHours))
  }))
}

const roomsTable = {
  caption: 'Ocupação por sala na semana de 10/11.',
  columns: [
    { key: 'room', label: 'Sala' },
    { key: 'booked', label: 'Horas ocupadas', numeric: true },
    { key: 'capacity', label: 'Capacidade', numeric: true },
    { key: 'pct', label: 'Ocupação', numeric: true }
  ],
  rows: OCCUPANCY_ROOMS.map(r => ({
    room: r.name,
    booked: `${r.bookedHours} h`,
    capacity: `${r.capacityHours} h`,
    pct: formatPct(occupancyPct(r.bookedHours, r.capacityHours))
  }))
}

const heatmapTable = {
  caption: 'Ocupação média por dia da semana e hora, últimas 4 semanas. "fechado" = fora do horário de funcionamento.',
  columns: [{ key: 'hour', label: 'Hora' }, ...HEATMAP_DAYS.map((d, i) => ({ key: `d${i}`, label: d, numeric: true }))],
  rows: HEATMAP_HOURS.map(row => ({
    hour: row.hour,
    ...Object.fromEntries(row.values.map((v, i) => [`d${i}`, v == null ? 'fechado' : `${v}%`]))
  }))
}

const roleLabel = { admin: 'Administrador', dentist: 'Dentista', reception: 'Recepção' }
</script>

<template>
  <div class="space-y-6 max-w-6xl">
    <!-- Aviso: o que é esta página -->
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
          Protótipo da JBK-136 · não mesclar
        </p>
        <p>
          Sugestão de UI para o Jardel avaliar. Todos os números são fictícios e fixos; não há API, endpoint nem migration.
          Fora do menu, só em desenvolvimento.
        </p>
      </div>
    </div>

    <PageHeader
      title="Gráficos: receita e ocupação"
      subtitle="Três variações de layout para a mesma informação. Troque a variação, o estado e a tabela alternativa na barra abaixo."
    />

    <!-- Uma linha de filtros acima de tudo -->
    <div class="flex flex-wrap items-center gap-x-6 gap-y-3">
      <SegmentedControl
        v-model="variant"
        :options="variantOptions"
      />
      <div class="flex items-center gap-2">
        <span class="text-caption text-muted">Estado</span>
        <SegmentedControl
          v-model="state"
          :options="stateOptions"
        />
      </div>
      <UButton
        :icon="showTable ? 'i-lucide-chart-column' : 'i-lucide-table'"
        :disabled="state !== 'data'"
        :aria-pressed="showTable"
        @click="tableOn = tableOn === '1' ? '0' : '1'"
      >
        {{ showTable ? 'Ver gráfico' : 'Ver como tabela' }}
      </UButton>
    </div>

    <!-- ═════════ A · Início: cards compactos ═════════ -->
    <section
      v-if="variant === 'a'"
      aria-labelledby="var-a"
      class="space-y-4"
    >
      <div class="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2
            id="var-a"
            class="text-h2 text-default"
          >
            A · Cards no Início
          </h2>
          <p class="text-body text-muted">
            Um número, a variação e uma sparkline. Cabe em 1 coluna no celular. Sem eixo: o detalhe fica em Relatórios.
          </p>
        </div>
        <div class="flex items-center gap-2">
          <span class="text-caption text-muted">Ver como</span>
          <SegmentedControl
            v-model="role"
            :options="[
              { value: 'admin', label: 'Admin' },
              { value: 'dentist', label: 'Dentista' },
              { value: 'reception', label: 'Recepção' }
            ]"
          />
        </div>
      </div>

      <div class="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
        <!-- Receita: só admin (AGENTS.md §7) -->
        <UCard v-if="role === 'admin'">
          <div class="flex items-center gap-2 text-caption text-muted">
            <UIcon
              name="i-lucide-wallet"
              class="w-4 h-4 text-[var(--color-primary)]"
            />
            Receita de novembro (até hoje)
          </div>
          <ProtoChartState
            :state="state"
            :height="96"
            empty-title="Sem recebimentos ainda"
            empty-description="Os pagamentos recebidos neste mês aparecem aqui."
          >
            <template v-if="showTable">
              <ProtoDataTable
                v-bind="revenueTable"
                :rows="revenueTable.rows.slice(-3)"
                visible
              />
            </template>
            <template v-else>
              <p class="mt-2 text-display text-default tnum">
                <Money :cents="currentMonth.netCents" />
              </p>
              <div class="mt-1 flex flex-wrap items-center gap-2">
                <ProtoDelta :value="revenueDelta" />
                <span class="text-caption text-muted">vs. 1 a 20 de outubro</span>
              </div>
              <div class="mt-4">
                <ProtoSparkline
                  :values="REVENUE_MONTHS.map(m => m.netCents)"
                  label="Receita líquida dos últimos 12 meses: de R$ 42.800,00 em dezembro a R$ 43.800,00 em novembro até hoje, com pico de R$ 61.200,00 em outubro."
                />
                <div class="mt-1 flex justify-between text-caption text-subtle">
                  <span>Dez</span><span>Nov</span>
                </div>
              </div>
              <ProtoDataTable
                v-bind="revenueTable"
                :visible="false"
              />
              <NuxtLink
                to="/prototipos/jbk-136?v=b"
                class="mt-3 inline-flex items-center gap-1 text-ui text-[var(--color-primary-soft-text)]"
              >
                Ver em Relatórios
                <UIcon
                  name="i-lucide-arrow-right"
                  class="w-4 h-4"
                />
              </NuxtLink>
            </template>
          </ProtoChartState>
        </UCard>

        <UCard>
          <div class="flex items-center gap-2 text-caption text-muted">
            <UIcon
              name="i-lucide-calendar-check"
              class="w-4 h-4 text-[var(--color-primary)]"
            />
            Ocupação da agenda (semana atual)
          </div>
          <ProtoChartState
            :state="state"
            :height="96"
            empty-title="Agenda sem horários"
            empty-description="Cadastre o horário de funcionamento e as salas para medir a ocupação."
          >
            <template v-if="showTable">
              <ProtoDataTable
                v-bind="weeksTable"
                :rows="weeksTable.rows.slice(-3)"
                visible
              />
            </template>
            <template v-else>
              <p class="mt-2 text-display text-default tnum">
                {{ formatPct(currentWeekPct) }}
              </p>
              <div class="mt-1 flex flex-wrap items-center gap-2">
                <ProtoDelta
                  :value="occupancyDeltaPp"
                  unit=" p.p."
                />
                <span class="text-caption text-muted">vs. semana passada, seg a qui</span>
              </div>
              <div class="mt-4">
                <ProtoSparkline
                  :values="OCCUPANCY_WEEKS.map(w => occupancyPct(w.bookedHours, w.capacityHours))"
                  label="Ocupação das últimas 8 semanas: de 67% na semana de 29/09 a 73% na semana atual, com pico de 84% na semana de 10/11."
                />
                <div class="mt-1 flex justify-between text-caption text-subtle">
                  <span>8 sem. atrás</span><span>Agora</span>
                </div>
              </div>
              <ProtoDataTable
                v-bind="weeksTable"
                :visible="false"
              />
              <p class="mt-3 text-caption text-muted tnum">
                {{ currentWeek.bookedHours }} de {{ currentWeek.capacityHours }} h ocupadas até quinta
              </p>
            </template>
          </ProtoChartState>
        </UCard>

        <UCard class="md:col-span-2 lg:col-span-1">
          <div class="flex items-center gap-2 text-caption text-muted">
            <UIcon
              name="i-lucide-door-open"
              class="w-4 h-4 text-[var(--color-primary)]"
            />
            Ocupação por sala (semana de 10/11)
          </div>
          <div class="mt-4">
            <ProtoChartState
              :state="state"
              :height="96"
              empty-title="Nenhuma sala cadastrada"
              empty-description="Cadastre as salas em Configurações."
            >
              <ProtoDataTable
                v-if="showTable"
                v-bind="roomsTable"
                visible
              />
              <ProtoRoomMeters
                v-else
                :rooms="OCCUPANCY_ROOMS"
              />
            </ProtoChartState>
          </div>
        </UCard>
      </div>
      <p
        v-if="role !== 'admin'"
        class="text-caption text-muted"
      >
        Como {{ roleLabel[role] }}, o card de receita não aparece: relatórios financeiros são só do administrador (§7). A ocupação fica visível para todos.
      </p>
    </section>

    <!-- ═════════ B · Relatórios: painel completo ═════════ -->
    <section
      v-else-if="variant === 'b'"
      aria-labelledby="var-b"
      class="space-y-4"
    >
      <div>
        <h2
          id="var-b"
          class="text-h2 text-default"
        >
          B · Painel em Relatórios (só admin)
        </h2>
        <p class="text-body text-muted">
          Eixos, linhas de grade, detalhe do mês/semana selecionado e a tabela alternativa. A versão completa de A.
        </p>
      </div>

      <SectionCard
        icon="i-lucide-wallet"
        title="Receita por mês"
      >
        <template #subtitle>
          Pagamentos recebidos menos estornos, por data de recebimento
        </template>
        <SegmentedControl
          v-model="period"
          class="mb-5"
          :options="[{ value: '6', label: '6 meses' }, { value: '12', label: '12 meses' }]"
        />
        <ProtoChartState
          :state="state"
          :height="180"
          empty-title="Nenhum recebimento no período"
          empty-description="Quando houver pagamentos, a receita de cada mês aparece aqui."
        >
          <ProtoDataTable
            v-bind="revenueTable"
            :visible="showTable"
          />
          <ProtoRevenueColumns
            v-show="!showTable"
            :months="months"
          />
        </ProtoChartState>
      </SectionCard>

      <SectionCard
        icon="i-lucide-calendar-check"
        title="Ocupação da agenda"
      >
        <template #subtitle>
          Horas com consulta não cancelada ÷ horas de funcionamento das salas
        </template>
        <SegmentedControl
          v-model="occView"
          class="mb-5"
          :options="[{ value: 'week', label: 'Por semana' }, { value: 'room', label: 'Por sala' }]"
        />
        <ProtoChartState
          :state="state"
          :height="160"
          empty-title="Agenda sem horários"
          empty-description="Cadastre o horário de funcionamento e as salas para medir a ocupação."
        >
          <template v-if="occView === 'week'">
            <ProtoDataTable
              v-bind="weeksTable"
              :visible="showTable"
            />
            <ProtoOccupancyStacked
              v-show="!showTable"
              :weeks="OCCUPANCY_WEEKS"
            />
          </template>
          <template v-else>
            <ProtoDataTable
              v-if="showTable"
              v-bind="roomsTable"
              visible
            />
            <ProtoRoomMeters
              v-else
              :rooms="OCCUPANCY_ROOMS"
            />
          </template>
        </ProtoChartState>
      </SectionCard>
    </section>

    <!-- ═════════ C · Ocupação: heatmap × barras empilhadas ═════════ -->
    <section
      v-else
      aria-labelledby="var-c"
      class="space-y-4"
    >
      <div>
        <h2
          id="var-c"
          class="text-h2 text-default"
        >
          C · Ocupação: heatmap × barras empilhadas
        </h2>
        <p class="text-body text-muted">
          Duas leituras do mesmo dado. As barras mostram a tendência semana a semana; o heatmap mostra onde estão os horários vagos no dia.
        </p>
      </div>

      <div class="grid gap-4 lg:grid-cols-2">
        <SectionCard
          icon="i-lucide-grid-3x3"
          title="Heatmap · dia × hora"
        >
          <template #subtitle>
            Média das últimas 4 semanas
          </template>
          <ProtoChartState
            :state="state"
            :height="300"
            empty-title="Agenda sem horários"
            empty-description="Cadastre o horário de funcionamento para ver o mapa de ocupação."
          >
            <ProtoDataTable
              v-bind="heatmapTable"
              :visible="showTable"
            />
            <ProtoOccupancyHeatmap v-show="!showTable" />
          </ProtoChartState>
          <template #footer>
            <p class="text-caption text-muted">
              <strong class="text-default">Bom para:</strong> achar buracos na agenda e horários de pico. <strong class="text-default">Limite:</strong> não mostra tendência no tempo.
            </p>
          </template>
        </SectionCard>

        <SectionCard
          icon="i-lucide-chart-column-stacked"
          title="Barras empilhadas · por semana"
        >
          <template #subtitle>
            Ocupado × livre, últimas 8 semanas
          </template>
          <ProtoChartState
            :state="state"
            :height="160"
            empty-title="Agenda sem horários"
            empty-description="Cadastre o horário de funcionamento e as salas para medir a ocupação."
          >
            <ProtoDataTable
              v-bind="weeksTable"
              :visible="showTable"
            />
            <ProtoOccupancyStacked
              v-show="!showTable"
              :weeks="OCCUPANCY_WEEKS"
            />
          </ProtoChartState>
          <template #footer>
            <p class="text-caption text-muted">
              <strong class="text-default">Bom para:</strong> ver se a ocupação sobe ou cai. <strong class="text-default">Limite:</strong> não diz em qual dia ou hora está o vazio.
            </p>
          </template>
        </SectionCard>
      </div>
    </section>
  </div>
</template>
