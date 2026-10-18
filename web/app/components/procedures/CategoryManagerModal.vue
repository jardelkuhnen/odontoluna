<script setup lang="ts">
/**
 * Lista as categorias do catálogo (admin): cria, renomeia e arquiva.
 * A API recusa arquivar categoria que ainda tem procedimentos ativos.
 */
import type { ProcedureCategory } from '~/types/api'
import { ApiError } from '~/composables/useApi'

interface Props {
  open: boolean
  categories: ProcedureCategory[]
}

defineProps<Props>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  /** Alguma categoria foi criada, editada ou arquivada. */
  'changed': []
}>()

const procedures = useProcedures()
const toast = useToast()

const isFormOpen = ref(false)
const editing = ref<ProcedureCategory | null>(null)

function openForm(category: ProcedureCategory | null) {
  editing.value = category
  isFormOpen.value = true
}

const archivingId = ref<string | null>(null)

async function archive(category: ProcedureCategory) {
  archivingId.value = category.id
  try {
    await procedures.archiveCategory(category.id)
    toast.add({ title: 'Categoria arquivada', color: 'success' })
    emit('changed')
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    // 409 (em uso): o toast do useApi já explica. 404: outra pessoa arquivou.
    if (err.status === 404) emit('changed')
  } finally {
    archivingId.value = null
  }
}
</script>

<template>
  <UModal
    :open="open"
    title="Categorias"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard :ui="{ root: 'w-full max-w-md' }">
        <template #header>
          <div class="flex items-center justify-between gap-3">
            <h2 class="text-h1 text-default">
              Categorias
            </h2>
            <div class="flex items-center gap-2">
              <UButton
                color="primary"
                variant="soft"
                icon="i-lucide-plus"
                size="sm"
                @click="openForm(null)"
              >
                Nova
              </UButton>
              <UButton
                variant="ghost"
                color="neutral"
                icon="i-lucide-x"
                size="sm"
                aria-label="Fechar"
                @click="emit('update:open', false)"
              />
            </div>
          </div>
        </template>

        <p
          v-if="!categories.length"
          class="text-body text-muted"
        >
          Nenhuma categoria cadastrada.
        </p>
        <div
          v-else
          class="divide-y divide-[var(--color-border-subtle)]"
        >
          <ListRow
            v-for="category in categories"
            :key="category.id"
          >
            <template #title>
              <span class="truncate">{{ category.name }}</span>
            </template>
            <template #actions>
              <UButton
                icon="i-lucide-pencil"
                size="xs"
                variant="ghost"
                color="neutral"
                :aria-label="`Editar ${category.name}`"
                @click="openForm(category)"
              />
              <UButton
                icon="i-lucide-archive"
                size="xs"
                variant="ghost"
                color="neutral"
                :loading="archivingId === category.id"
                :aria-label="`Arquivar ${category.name}`"
                @click="archive(category)"
              />
            </template>
          </ListRow>
        </div>
      </UCard>
    </template>
  </UModal>

  <CategoryFormModal
    v-model:open="isFormOpen"
    :category="editing"
    @saved="emit('changed')"
  />
</template>
