<script setup lang="ts">
/**
 * Ficha técnica do procedimento: materiais e quantidade consumida por
 * execução. A baixa de estoque da consulta usa esta lista. Só admin edita.
 */
import type { Material } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ procedureId: string }>()

const emit = defineEmits<{ saved: [] }>()

const inventory = useInventory()
const toast = useToast()

const rows = ref<UsageDraft[]>([])
const catalog = ref<Material[]>([])
const isLoading = ref(true)
const isSaving = ref(false)
const error = ref<string | null>(null)
const rowErrors = ref<Record<number, string>>({})
const picked = ref('')

const available = computed(() => {
  const used = new Set(rows.value.map(r => r.material_id))
  return catalog.value
    .filter(m => m.active && !used.has(m.id))
    .map(m => ({ value: m.id, label: `${m.name} (${unitLabel(m.unit, 2)})` }))
})

async function load() {
  isLoading.value = true
  error.value = null
  try {
    const [sheet, list] = await Promise.all([
      inventory.procedureSheet(props.procedureId),
      inventory.list({ page: 1, pageSize: 100 })
    ])
    rows.value = sheet.map(usageToDraft)
    catalog.value = list.data
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    error.value = err.message || 'Não foi possível carregar a ficha técnica.'
  } finally {
    isLoading.value = false
  }
}

watch(() => props.procedureId, load, { immediate: true })

function add(materialId: string) {
  const m = catalog.value.find(x => x.id === materialId)
  if (!m) return
  rows.value.push({ material_id: m.id, material_name: m.name, unit: m.unit, quantity: '1' })
  picked.value = ''
}

function remove(index: number) {
  rows.value.splice(index, 1)
  rowErrors.value = {}
}

async function save() {
  rowErrors.value = usageDraftErrors(rows.value)
  error.value = null
  if (Object.keys(rowErrors.value).length) return
  isSaving.value = true
  try {
    const saved = await inventory.saveProcedureSheet(props.procedureId, rows.value.map(r => ({
      material_id: r.material_id,
      quantity: parseQuantity(r.quantity) ?? 0
    })))
    rows.value = saved.map(usageToDraft)
    toast.add({ title: 'Ficha técnica salva', color: 'success' })
    emit('saved')
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    error.value = err.message
  } finally {
    isSaving.value = false
  }
}
</script>

<template>
  <div
    class="space-y-4"
    data-testid="procedure-materials"
  >
    <p class="text-body text-muted">
      Materiais consumidos a cada execução. Ao concluir a consulta, o sistema dá baixa nesta quantidade.
    </p>
    <UAlert
      v-if="error"
      color="error"
      variant="soft"
      icon="i-lucide-alert-circle"
      :description="error"
    />
    <USkeleton
      v-if="isLoading"
      class="h-16 w-full"
    />
    <template v-else>
      <p
        v-if="!rows.length"
        class="text-body text-muted"
      >
        Nenhum material na ficha. O procedimento não dá baixa no estoque.
      </p>
      <ul
        v-else
        class="space-y-2"
      >
        <li
          v-for="(r, i) in rows"
          :key="r.material_id"
          class="flex items-start gap-2"
        >
          <span class="flex-1 min-w-0 pt-1.5 text-ui text-default truncate">{{ r.material_name }}</span>
          <UFormField
            :error="rowErrors[i]"
            class="w-28"
          >
            <UInput
              v-model="r.quantity"
              inputmode="decimal"
              autocomplete="off"
              :aria-label="`Quantidade de ${r.material_name}`"
              data-testid="sheet-quantity"
            />
          </UFormField>
          <span class="pt-1.5 w-10 text-caption text-muted">{{ unitLabel(r.unit, parseQuantity(r.quantity) ?? 2) }}</span>
          <UButton
            variant="ghost"
            color="neutral"
            size="xs"
            icon="i-lucide-trash-2"
            :aria-label="`Remover ${r.material_name}`"
            @click="remove(i)"
          />
        </li>
      </ul>

      <USelect
        v-if="available.length"
        v-model="picked"
        :items="available"
        placeholder="Adicionar material"
        icon="i-lucide-plus"
        class="w-full"
        data-testid="sheet-add"
        @update:model-value="add"
      />
      <p
        v-else-if="!catalog.length"
        class="text-caption text-muted"
      >
        Cadastre materiais em Estoque para montar a ficha.
      </p>

      <div class="flex justify-end">
        <UButton
          color="primary"
          :loading="isSaving"
          data-testid="sheet-save"
          @click="save"
        >
          Salvar ficha técnica
        </UButton>
      </div>
    </template>
  </div>
</template>
