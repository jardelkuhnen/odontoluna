<script setup lang="ts">
/**
 * /inventory — materiais com saldo e mínimo. Todos os papéis consultam e
 * veem o histórico; cadastro, entrada e ajuste são de admin e recepção
 * (AGENTS.md §7). Busca, filtro e página ficam na URL.
 */
import type { Material } from '~/types/api'

useSeoMeta({ title: 'Estoque · OdontoLuna' })

const route = useRoute()
const router = useRouter()
const inventory = useInventory()
const auth = useAuth()
const lowStock = useLowStock()

const canWrite = computed(() => auth.hasRole(...STOCK_WRITE_ROLES))

function first(v: unknown): string {
  return (Array.isArray(v) ? v[0] : v) ?? ''
}

const filters = computed(() => {
  const page = Number.parseInt(first(route.query.page), 10)
  return {
    q: first(route.query.q).trim(),
    belowMin: first(route.query.below_min) === 'true',
    page: Number.isInteger(page) && page > 1 ? page : 1
  }
})

const { data, status, error, refresh } = await useAsyncData(
  'inventory:list',
  () => inventory.list(filters.value),
  { watch: [filters] }
)

const rows = computed(() => data.value?.data ?? [])
const total = computed(() => data.value?.meta.total ?? 0)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / MATERIALS_PAGE_SIZE)))
const isLoading = computed(() => status.value === 'pending' && !data.value)
const isFiltered = computed(() => !!filters.value.q || filters.value.belowMin)

const search = ref(filters.value.q)
watch(() => filters.value.q, (q) => {
  if (q !== search.value.trim()) search.value = q
})

function setFilters(patch: Partial<typeof filters.value>) {
  const next = { ...filters.value, page: 1, ...patch }
  const query: Record<string, string> = {}
  if (next.q) query.q = next.q
  if (next.belowMin) query.below_min = 'true'
  if (next.page > 1) query.page = String(next.page)
  router.replace({ query })
}

function onSearch(q: string) {
  if (q.trim() !== filters.value.q) setFilters({ q: q.trim() })
}

const belowMinFilter = computed({
  get: () => filters.value.belowMin,
  set: (v: boolean) => setFilters({ belowMin: v })
})

// --- Ações --------------------------------------------------------------

type Action = 'form' | 'entry' | 'adjust' | 'history'
const action = ref<Action | null>(null)
const selected = ref<Material | null>(null)

function open(a: Action, material: Material | null) {
  selected.value = material
  action.value = a
}

const isOpen = (a: Action) => computed({
  get: () => action.value === a,
  set: (v: boolean) => {
    if (!v) action.value = null
  }
})
const formOpen = isOpen('form')
const entryOpen = isOpen('entry')
const adjustOpen = isOpen('adjust')
const historyOpen = isOpen('history')

// Mudou o saldo ou o mínimo: atualiza a lista e o aviso global.
async function onChanged() {
  await Promise.all([refresh(), lowStock.refresh()])
}
</script>

<template>
  <div>
    <DataListLayout
      title="Estoque"
      subtitle="Materiais da clínica, com saldo e mínimo. O estoque é só aviso: nunca trava uma consulta."
      :loading="isLoading"
      :empty="!rows.length"
      :error="error ? 'Não foi possível carregar o estoque.' : null"
      :page="filters.page"
      :page-size="MATERIALS_PAGE_SIZE"
      :total="total"
      :total-pages="totalPages"
      @update:page="(page) => setFilters({ page })"
    >
      <template
        v-if="canWrite"
        #actions
      >
        <UButton
          color="primary"
          variant="soft"
          icon="i-lucide-plus"
          data-testid="new-material"
          @click="open('form', null)"
        >
          <span class="hidden sm:inline">Novo material</span>
          <span class="sm:hidden">Novo</span>
        </UButton>
      </template>

      <template #toolbar>
        <div class="flex flex-col sm:flex-row sm:items-center gap-2">
          <SearchBar
            v-model="search"
            placeholder="Buscar material"
            max-width="w-full sm:max-w-md"
            @update:debounced="onSearch"
          />
          <UCheckbox
            v-model="belowMinFilter"
            label="Só abaixo do mínimo"
            class="sm:ml-auto"
            data-testid="below-min-filter"
          />
        </div>
      </template>

      <template #empty>
        <EmptyState
          icon="i-lucide-package"
          :title="isFiltered ? 'Nenhum material encontrado' : 'Nenhum material cadastrado'"
          :description="isFiltered
            ? 'Confira a busca ou o filtro.'
            : canWrite ? 'Cadastre os materiais para controlar o estoque.' : 'A clínica ainda não cadastrou materiais.'"
        >
          <template
            v-if="canWrite && !isFiltered"
            #actions
          >
            <UButton
              color="primary"
              variant="soft"
              icon="i-lucide-plus"
              @click="open('form', null)"
            >
              Novo material
            </UButton>
          </template>
        </EmptyState>
      </template>

      <template #rows>
        <ListRow
          v-for="m in rows"
          :key="m.id"
          data-testid="material-row"
        >
          <template #title>
            <span class="truncate">{{ m.name }}</span>
            <UBadge
              v-if="!m.active"
              color="neutral"
              variant="subtle"
              size="sm"
            >
              Inativo
            </UBadge>
          </template>
          <template #subtitle>
            Mínimo: <span class="tnum">{{ formatStock(m.min_stock, m.unit) }}</span>
          </template>
          <template #meta>
            <div class="flex items-center gap-2">
              <UBadge
                v-if="m.below_min"
                :color="m.balance < 0 ? 'error' : 'warning'"
                variant="subtle"
                size="sm"
                icon="i-lucide-triangle-alert"
              >
                {{ m.balance < 0 ? 'Negativo' : 'Abaixo do mínimo' }}
              </UBadge>
              <span
                class="text-ui tnum"
                :class="m.balance < 0 ? 'font-semibold text-[var(--color-danger-text)]' : 'text-default'"
                data-testid="material-balance"
              >{{ formatStock(m.balance, m.unit) }}</span>
            </div>
          </template>
          <template #actions>
            <template v-if="canWrite">
              <UButton
                icon="i-lucide-package-plus"
                size="xs"
                variant="ghost"
                color="neutral"
                :aria-label="`Entrada de ${m.name}`"
                title="Entrada"
                data-testid="entry-action"
                @click="open('entry', m)"
              />
              <UButton
                icon="i-lucide-scale"
                size="xs"
                variant="ghost"
                color="neutral"
                :aria-label="`Ajustar ${m.name}`"
                title="Ajuste"
                data-testid="adjust-action"
                @click="open('adjust', m)"
              />
            </template>
            <UButton
              icon="i-lucide-history"
              size="xs"
              variant="ghost"
              color="neutral"
              :aria-label="`Histórico de ${m.name}`"
              title="Histórico"
              data-testid="history-action"
              @click="open('history', m)"
            />
            <UButton
              v-if="canWrite"
              icon="i-lucide-pencil"
              size="xs"
              variant="ghost"
              color="neutral"
              :aria-label="`Editar ${m.name}`"
              title="Editar"
              @click="open('form', m)"
            />
          </template>
        </ListRow>
      </template>
    </DataListLayout>

    <MaterialFormModal
      v-model:open="formOpen"
      :material="selected"
      @saved="onChanged"
    />
    <StockEntryModal
      v-model:open="entryOpen"
      :material="selected"
      @saved="onChanged"
    />
    <StockAdjustModal
      v-model:open="adjustOpen"
      :material="selected"
      @saved="onChanged"
    />
    <StockHistoryModal
      v-model:open="historyOpen"
      :material="selected"
    />
  </div>
</template>
