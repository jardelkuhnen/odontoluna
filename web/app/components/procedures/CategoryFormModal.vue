<script setup lang="ts">
/**
 * Cadastro e edição de uma categoria do catálogo. Sem `category`, cria no
 * fim da lista; com `category`, edita mantendo a posição.
 */
import type { ProcedureCategory } from '~/types/api'
import { ApiError } from '~/composables/useApi'

interface Props {
  open: boolean
  /** Categoria em edição; null cria uma nova. */
  category?: ProcedureCategory | null
}

const props = withDefaults(defineProps<Props>(), {
  category: null
})

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': [category: ProcedureCategory]
}>()

const procedures = useProcedures()
const toast = useToast()

const name = ref('')
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

const isEdit = computed(() => !!props.category)
const title = computed(() => isEdit.value ? 'Editar categoria' : 'Nova categoria')

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  name.value = props.category?.name ?? ''
  fieldErrors.value = {}
  formError.value = null
}, { immediate: true })

function close() {
  emit('update:open', false)
}

async function save() {
  if (!name.value.trim()) {
    fieldErrors.value = { name: 'Campo obrigatório' }
    return
  }
  isSubmitting.value = true
  fieldErrors.value = {}
  formError.value = null
  try {
    const input = { name: name.value.trim() }
    const saved = props.category
      ? await procedures.updateCategory(props.category.id, { ...input, position: props.category.position })
      : await procedures.createCategory(input)
    toast.add({ title: isEdit.value ? 'Categoria atualizada' : 'Categoria cadastrada', color: 'success' })
    close()
    emit('saved', saved)
  } catch (err) {
    if (!(err instanceof ApiError)) {
      toast.add({ title: 'Erro', description: 'Não foi possível salvar a categoria.', color: 'error' })
      throw err
    }
    fieldErrors.value = err.fields
    // Nome repetido volta como 409, sem campo: mostra junto do nome.
    if (err.status === 409) fieldErrors.value = { name: err.message }
    else if (!Object.keys(err.fields).length) formError.value = err.message
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <UModal
    :open="open"
    :title="title"
    @update:open="emit('update:open', $event)"
  >
    <template #content>
      <UCard :ui="{ root: 'w-full max-w-md' }">
        <template #header>
          <div class="flex items-center justify-between">
            <h2 class="text-h1 text-default">
              {{ title }}
            </h2>
            <UButton
              variant="ghost"
              color="neutral"
              icon="i-lucide-x"
              size="sm"
              aria-label="Fechar"
              @click="close"
            />
          </div>
        </template>

        <form
          id="category-form"
          class="space-y-4"
          novalidate
          @submit.prevent="save"
        >
          <UAlert
            v-if="formError"
            color="error"
            variant="soft"
            icon="i-lucide-alert-circle"
            :description="formError"
          />
          <UFormField
            label="Nome"
            name="name"
            required
            :error="fieldErrors.name"
          >
            <UInput
              v-model="name"
              maxlength="60"
              placeholder="Dentística"
              autocomplete="off"
              class="w-full"
            />
          </UFormField>
        </form>

        <template #footer>
          <div class="flex justify-end gap-3">
            <UButton
              variant="outline"
              color="neutral"
              @click="close"
            >
              Cancelar
            </UButton>
            <UButton
              type="submit"
              form="category-form"
              color="primary"
              :loading="isSubmitting"
            >
              Salvar
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
