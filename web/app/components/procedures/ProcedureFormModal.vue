<script setup lang="ts">
/** Cadastro e edição de um procedimento do catálogo. */
import type { Procedure, ProcedureCategory } from '~/types/api'
import { ApiError } from '~/composables/useApi'

interface Props {
  open: boolean
  categories: ProcedureCategory[]
  /** Procedimento em edição; null cria um novo. */
  procedure?: Procedure | null
  /** Categoria pré-selecionada no cadastro. */
  defaultCategoryId?: string
}

const props = withDefaults(defineProps<Props>(), {
  procedure: null,
  defaultCategoryId: ''
})

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': [procedure: Procedure]
}>()

const procedures = useProcedures()
const toast = useToast()

const form = reactive(emptyProcedureForm())
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

const isEdit = computed(() => !!props.procedure)
// Edição tem duas abas: os dados e a ficha técnica (materiais consumidos).
const tab = ref<'data' | 'materials'>('data')
const tabItems = [
  { label: 'Dados', value: 'data' },
  { label: 'Materiais', value: 'materials' }
]
const title = computed(() => isEdit.value ? 'Editar procedimento' : 'Novo procedimento')
const categoryItems = computed(() =>
  props.categories.map(c => ({ value: c.id, label: c.name }))
)

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  tab.value = 'data'
  const firstCategory = props.defaultCategoryId || props.categories[0]?.id || ''
  Object.assign(form, props.procedure ? procedureToForm(props.procedure) : emptyProcedureForm(firstCategory))
  fieldErrors.value = {}
  formError.value = null
}, { immediate: true })

function close() {
  emit('update:open', false)
}

async function save() {
  const input = formToProcedureInput(form)
  const errors: Record<string, string> = {}
  if (!input.category_id) errors.category_id = 'Campo obrigatório'
  if (!input.name) errors.name = 'Campo obrigatório'
  if (input.price_cents === null) errors.price_cents = 'Informe um valor, como 150,00'
  if (input.duration_minutes === null) errors.duration_minutes = 'Campo obrigatório'
  if (Object.keys(errors).length) {
    fieldErrors.value = errors
    return
  }

  isSubmitting.value = true
  fieldErrors.value = {}
  formError.value = null
  try {
    const saved = props.procedure
      ? await procedures.update(props.procedure.id, input)
      : await procedures.create(input)
    toast.add({ title: isEdit.value ? 'Procedimento atualizado' : 'Procedimento cadastrado', color: 'success' })
    close()
    emit('saved', saved)
  } catch (err) {
    if (!(err instanceof ApiError)) {
      toast.add({ title: 'Erro', description: 'Não foi possível salvar o procedimento.', color: 'error' })
      throw err
    }
    fieldErrors.value = err.fields
    // Código repetido volta como 409, sem campo: mostra junto do código.
    if (err.status === 409) fieldErrors.value = { code: err.message }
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
      <UCard :ui="{ root: 'w-full max-w-lg' }">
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

        <UTabs
          v-if="isEdit"
          v-model="tab"
          :items="tabItems"
          :content="false"
          class="mb-4"
          data-testid="procedure-tabs"
        />

        <ProcedureMaterialsPanel
          v-if="procedure && tab === 'materials'"
          :procedure-id="procedure.id"
        />

        <form
          v-show="tab === 'data'"
          id="procedure-form"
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
              v-model="form.name"
              maxlength="120"
              placeholder="Limpeza e profilaxia"
              autocomplete="off"
              class="w-full"
            />
          </UFormField>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <UFormField
              label="Categoria"
              name="category_id"
              required
              :error="fieldErrors.category_id"
            >
              <USelect
                v-model="form.category_id"
                :items="categoryItems"
                placeholder="Selecione"
                class="w-full"
              />
            </UFormField>
            <UFormField
              label="Código"
              name="code"
              hint="Opcional"
              :error="fieldErrors.code"
            >
              <UInput
                v-model="form.code"
                maxlength="20"
                autocomplete="off"
                class="w-full"
              />
            </UFormField>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <UFormField
              label="Preço (R$)"
              name="price_cents"
              required
              :error="fieldErrors.price_cents"
            >
              <UInput
                v-model="form.price"
                inputmode="decimal"
                placeholder="150,00"
                autocomplete="off"
                class="w-full"
              />
            </UFormField>
            <UFormField
              label="Duração (min)"
              name="duration_minutes"
              required
              :error="fieldErrors.duration_minutes"
            >
              <UInput
                v-model.number="form.duration_minutes"
                type="number"
                min="5"
                max="480"
                step="5"
                class="w-full"
              />
            </UFormField>
          </div>

          <UFormField
            label="Descrição"
            name="description"
            hint="Opcional"
            :error="fieldErrors.description"
          >
            <UTextarea
              v-model="form.description"
              maxlength="1000"
              :rows="3"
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
              {{ tab === 'data' ? 'Cancelar' : 'Fechar' }}
            </UButton>
            <UButton
              v-if="tab === 'data'"
              type="submit"
              form="procedure-form"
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
