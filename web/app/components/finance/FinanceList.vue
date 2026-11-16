<script setup lang="ts" generic="T extends { status: PayableStatus }">
/**
 * Card da lista do Financeiro, igual em "A receber" e "A pagar": cabeçalho de
 * colunas, grupos com quantidade e soma, linhas (slot `row`), rodapé com total
 * e paginação. Os estados de carregando e vazio ficam aqui; o de erro, na página.
 */
import type { PayableStatus } from '~/types/payables'
import type { FinanceGroupView } from '~/utils/finance'

const props = defineProps<{
  groups: FinanceGroupView<T>[]
  columns: { label: string, right?: boolean }[]
  /** Colunas da grade (classe Tailwind), a mesma no cabeçalho e nas linhas. */
  gridClass: string
  /** Largura mínima do conteúdo, que rola na horizontal dentro do card. */
  minWidthClass: string
  rowKey: (item: T) => string
  /** Primeira carga: mostra o esqueleto no lugar da lista. */
  loading: boolean
  /** Recarregando: a lista continua visível, esmaecida. */
  pending: boolean
  emptyDescription: string
  /** Singular e plural do que o grupo conta: "conta", "contas". */
  noun: [string, string]
  footer: { text: string, totalCents: number } | null
  page: number
  totalPages: number
  total: number
  pageSize: number
  /** Prefixo dos data-testid: "payables" → `payables-group-overdue`, `payables-footer`. */
  testPrefix: string
  /** data-testid de cada linha. */
  rowTestid: string
}>()

const emit = defineEmits<{ 'update:page': [value: number] }>()

const GRID_BASE = 'grid gap-x-3 items-center px-4'
</script>

<template>
  <UCard
    class="flex-[999_1_40rem] min-w-0"
    :ui="{ body: 'p-0 sm:p-0' }"
  >
    <div
      v-if="loading"
      class="p-4 space-y-3"
    >
      <USkeleton
        v-for="i in 5"
        :key="i"
        class="h-14 w-full"
      />
    </div>

    <EmptyState
      v-else-if="!groups.length"
      icon="i-lucide-receipt"
      :title="`Nenhuma ${noun[0]} por aqui`"
      :description="emptyDescription"
    />

    <template v-else>
      <div
        class="overflow-x-auto"
        :class="pending ? 'opacity-60' : ''"
      >
        <div :class="minWidthClass">
          <div
            :class="[GRID_BASE, gridClass]"
            class="py-2.5 text-caption font-semibold text-muted"
          >
            <span
              v-for="c in columns"
              :key="c.label"
              :class="c.right ? 'text-right' : ''"
            >{{ c.label }}</span>
          </div>

          <template
            v-for="group in groups"
            :key="group.status"
          >
            <div
              class="flex items-center justify-between gap-3 px-4 py-2 bg-surface-muted text-caption font-semibold text-muted"
              :data-testid="`${testPrefix}-group-${group.status}`"
            >
              <span>{{ group.title }}</span>
              <span class="tnum">{{ countLabel(group.count, noun[0], noun[1]) }} · {{ formatMoney(group.totalCents) }}</span>
            </div>
            <div
              v-for="item in group.items"
              :key="rowKey(item)"
              :class="[GRID_BASE, gridClass]"
              class="min-h-14 py-2 border-b border-subtle"
              :data-testid="rowTestid"
            >
              <slot
                name="row"
                :item="item"
              />
            </div>
          </template>
        </div>
      </div>

      <div
        v-if="footer"
        class="flex flex-wrap items-center justify-between gap-2 px-4 py-3 text-caption text-muted"
        :data-testid="`${testPrefix}-footer`"
      >
        <span class="tnum">{{ footer.text }}</span>
        <span class="text-ui font-semibold text-default tnum">Total: {{ formatMoney(footer.totalCents) }}</span>
      </div>
      <div class="px-4 pb-4 -mt-4">
        <PaginationBar
          :page="page"
          :total-pages="props.totalPages"
          :total="total"
          :page-size="pageSize"
          @update:page="emit('update:page', $event)"
        />
      </div>
    </template>
  </UCard>
</template>
