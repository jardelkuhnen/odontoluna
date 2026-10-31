<script setup lang="ts">
/** Cadastro e edição de um material do estoque. */
import type { Material } from '~/types/api'
import { ApiError } from '~/composables/useApi'

interface Props {
  open: boolean
  /** Material em edição; null cria um novo. */
  material?: Material | null
}

const props = withDefaults(defineProps<Props>(), { material: null })

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': [material: Material]
}>()

const inventory = useInventory()
const toast = useToast()

const form = reactive(emptyMaterialForm())
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

const isEdit = computed(() => !!props.material)
const title = computed(() => isEdit.value ? 'Editar material' : 'Novo material')

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, props.material ? materialToForm(props.material) : emptyMaterialForm())
  fieldErrors.value = {}
  formError.value = null
}, { immediate: true })

function close() {
  emit('update:open', false)
}

async function save() {
  fieldErrors.value = materialFormErrors(form)
  formError.value = null
  if (Object.keys(fieldErrors.value).length) return
  isSubmitting.value = true
  try {
    const input = formToMaterialInput(form)
    const saved = props.material
      ? await inventory.update(props.material.id, input)
      : await inventory.create(input)
    toast.add({ title: isEdit.value ? 'Material atualizado' : 'Material cadastrado', color: 'success' })
    close()
    emit('saved', saved)
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    // Nome repetido volta como 409, sem campo.
    if (err.status === 409) fieldErrors.value = { name: err.message }
    else if (Object.keys(err.fields).length) fieldErrors.value = err.fields
    else formError.value = err.message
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

        <form
          id="material-form"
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
              placeholder="Luvas de procedimento"
              autocomplete="off"
              class="w-full"
            />
          </UFormField>
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <UFormField
              label="Unidade"
              name="unit"
              required
              :error="fieldErrors.unit"
            >
              <USelect
                v-model="form.unit"
                :items="UNIT_OPTIONS"
                class="w-full"
              />
            </UFormField>
            <UFormField
              label="Estoque mínimo"
              name="min_stock"
              required
              hint="Abaixo dele, o aviso aparece"
              :error="fieldErrors.min_stock"
            >
              <UInput
                v-model="form.min_stock"
                inputmode="decimal"
                autocomplete="off"
                class="w-full"
              />
            </UFormField>
          </div>
          <UCheckbox
            v-if="isEdit"
            v-model="form.active"
            label="Material ativo"
            description="Inativo não entra no aviso de estoque baixo."
          />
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
              form="material-form"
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
