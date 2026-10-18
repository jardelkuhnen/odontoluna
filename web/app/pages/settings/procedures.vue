<script setup lang="ts">
/**
 * /settings/procedures — catálogo de procedimentos e categorias. Todos os
 * papéis leem; só admin cria, edita e arquiva (AGENTS.md §7). Busca,
 * categoria e página ficam na URL.
 */
import type { Procedure } from '~/types/api'
import { ApiError } from '~/composables/useApi'

useSeoMeta({ title: 'Catálogo · OdontoLuna' })

const route = useRoute()
const router = useRouter()
const procedures = useProcedures()
const auth = useAuth()
const toast = useToast()

const isAdmin = computed(() => auth.hasRole('admin'))
const filters = computed(() => parseProcedureListQuery(route.query))

const { data: categories, refresh: refreshCategories } = await useAsyncData(
  'procedures:categories',
  () => procedures.listCategories()
)
const categoryList = computed(() => categories.value ?? [])
const categoryName = computed(() =>
  new Map(categoryList.value.map(c => [c.id, c.name]))
)

const { data, status, error, refresh } = await useAsyncData(
  'procedures:list',
  () => procedures.list(filters.value),
  { watch: [filters] }
)

const rows = computed(() => data.value?.data ?? [])
const total = computed(() => data.value?.meta.total ?? 0)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PROCEDURES_PAGE_SIZE)))
const isLoading = computed(() => status.value === 'pending' && !data.value)
const isFiltered = computed(() => !!filters.value.q || !!filters.value.categoryId)

const search = ref(filters.value.q)
watch(() => filters.value.q, (q) => {
  if (q !== search.value.trim()) search.value = q
})

function setFilters(patch: Partial<ProcedureListQuery>) {
  // Mudar busca ou categoria volta para a primeira página.
  const next = { ...filters.value, page: 1, ...patch }
  router.replace({ query: procedureListRouteQuery(next) })
}

function onSearch(q: string) {
  if (q.trim() !== filters.value.q) setFilters({ q: q.trim() })
}

const ALL = 'all'
const categoryItems = computed(() => [
  { value: ALL, label: 'Todas as categorias' },
  ...categoryList.value.map(c => ({ value: c.id, label: c.name }))
])
const categoryFilter = computed({
  get: () => filters.value.categoryId || ALL,
  set: (v: string) => setFilters({ categoryId: v === ALL ? '' : v })
})

// --- Escrita (admin) ----------------------------------------------------

const isFormOpen = ref(false)
const editing = ref<Procedure | null>(null)

function openForm(procedure: Procedure | null) {
  editing.value = procedure
  isFormOpen.value = true
}

const isCategoriesOpen = ref(false)

async function onCategoriesChanged() {
  await Promise.all([refreshCategories(), refresh()])
}

const archiving = ref<Procedure | null>(null)
const isArchiveOpen = computed({
  get: () => !!archiving.value,
  set: (open: boolean) => {
    if (!open) archiving.value = null
  }
})
const isArchiving = ref(false)

async function archive(procedure: Procedure) {
  isArchiving.value = true
  try {
    await procedures.archive(procedure.id)
    toast.add({ title: 'Procedimento arquivado', color: 'success' })
    archiving.value = null
    await refresh()
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    // 404: outra pessoa já arquivou; a lista atualizada resolve.
    if (err.status === 404) {
      archiving.value = null
      await refresh()
    }
  } finally {
    isArchiving.value = false
  }
}
</script>

<template>
  <div>
    <UButton
      v-if="isAdmin"
      variant="ghost"
      color="neutral"
      icon="i-lucide-arrow-left"
      size="sm"
      to="/settings"
      class="-ml-2 mb-3"
    >
      Configurações
    </UButton>

    <DataListLayout
      title="Catálogo"
      subtitle="Procedimentos e preços usados nos orçamentos."
      :loading="isLoading"
      :empty="!rows.length"
      :error="error ? 'Não foi possível carregar o catálogo.' : null"
      :page="filters.page"
      :page-size="PROCEDURES_PAGE_SIZE"
      :total="total"
      :total-pages="totalPages"
      @update:page="(page) => setFilters({ page })"
    >
      <template
        v-if="isAdmin"
        #actions
      >
        <UButton
          color="neutral"
          variant="outline"
          icon="i-lucide-folder-cog"
          @click="isCategoriesOpen = true"
        >
          <span class="hidden sm:inline">Categorias</span>
        </UButton>
        <UButton
          color="primary"
          variant="soft"
          icon="i-lucide-plus"
          :disabled="!categoryList.length"
          @click="openForm(null)"
        >
          <span class="hidden sm:inline">Novo procedimento</span>
          <span class="sm:hidden">Novo</span>
        </UButton>
      </template>

      <template #toolbar>
        <div class="flex flex-col sm:flex-row sm:items-center gap-2">
          <SearchBar
            v-model="search"
            placeholder="Buscar por nome ou código"
            max-width="w-full sm:max-w-md"
            @update:debounced="onSearch"
          />
          <USelect
            v-model="categoryFilter"
            :items="categoryItems"
            icon="i-lucide-folder"
            aria-label="Filtrar por categoria"
            class="w-full sm:w-56 sm:ml-auto"
          />
        </div>
      </template>

      <template #empty>
        <EmptyState
          icon="i-lucide-clipboard-list"
          :title="isFiltered ? 'Nenhum procedimento encontrado' : 'Catálogo vazio'"
          :description="isFiltered
            ? 'Confira a busca ou escolha outra categoria.'
            : isAdmin
              ? (categoryList.length
                ? 'Cadastre o primeiro procedimento da clínica.'
                : 'Crie uma categoria para começar a cadastrar procedimentos.')
              : 'Nenhum procedimento cadastrado ainda.'"
        >
          <template
            v-if="isAdmin && !isFiltered"
            #actions
          >
            <UButton
              v-if="categoryList.length"
              color="primary"
              variant="soft"
              icon="i-lucide-plus"
              @click="openForm(null)"
            >
              Novo procedimento
            </UButton>
            <UButton
              v-else
              color="primary"
              variant="soft"
              icon="i-lucide-folder-plus"
              @click="isCategoriesOpen = true"
            >
              Nova categoria
            </UButton>
          </template>
        </EmptyState>
      </template>

      <template #rows>
        <ListRow
          v-for="procedure in rows"
          :key="procedure.id"
        >
          <template #title>
            <span class="truncate">{{ procedure.name }}</span>
            <span
              v-if="procedure.code"
              class="text-caption text-subtle tnum"
            >{{ procedure.code }}</span>
          </template>
          <template #subtitle>
            {{ categoryName.get(procedure.category_id) }} · {{ formatDuration(procedure.duration_minutes) }}
          </template>
          <template #meta>
            <Money
              :cents="procedure.price_cents"
              strong
            />
          </template>
          <template
            v-if="isAdmin"
            #actions
          >
            <UButton
              icon="i-lucide-pencil"
              size="xs"
              variant="ghost"
              color="neutral"
              :aria-label="`Editar ${procedure.name}`"
              @click="openForm(procedure)"
            />
            <UButton
              icon="i-lucide-archive"
              size="xs"
              variant="ghost"
              color="neutral"
              :aria-label="`Arquivar ${procedure.name}`"
              @click="archiving = procedure"
            />
          </template>
        </ListRow>
      </template>
    </DataListLayout>

    <template v-if="isAdmin">
      <ProcedureFormModal
        v-model:open="isFormOpen"
        :categories="categoryList"
        :procedure="editing"
        :default-category-id="filters.categoryId"
        @saved="refresh()"
      />

      <CategoryManagerModal
        v-model:open="isCategoriesOpen"
        :categories="categoryList"
        @changed="onCategoriesChanged"
      />

      <UModal
        v-model:open="isArchiveOpen"
        title="Arquivar procedimento"
      >
        <template #content>
          <UCard v-if="archiving">
            <template #header>
              <h2 class="text-h1 text-default">
                Arquivar {{ archiving.name }}?
              </h2>
            </template>
            <p class="text-body text-muted">
              O procedimento sai do catálogo e deixa de aparecer em novos orçamentos. Orçamentos já feitos continuam como estão.
            </p>
            <template #footer>
              <div class="flex justify-end gap-3">
                <UButton
                  variant="outline"
                  color="neutral"
                  @click="archiving = null"
                >
                  Cancelar
                </UButton>
                <UButton
                  color="error"
                  :loading="isArchiving"
                  @click="archive(archiving)"
                >
                  Arquivar
                </UButton>
              </div>
            </template>
          </UCard>
        </template>
      </UModal>
    </template>
  </div>
</template>
