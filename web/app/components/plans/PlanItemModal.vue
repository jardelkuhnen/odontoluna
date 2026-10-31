<script setup lang="ts">
/**
 * Adiciona um item do catálogo ao plano (fixo, com sessões previstas, ou
 * manutenção, com intervalo entre visitas) ou edita um item já incluído. Só
 * devolve o formulário; quem grava é a página, que repassa os erros da API em
 * `errors`.
 */
import type { PlanItemType, Procedure, Professional } from '~/types/api'

interface Props {
  open: boolean
  /** Item em edição; null escolhe um procedimento novo. */
  item?: PlanItemForm | null
  professionals: Professional[]
  loading?: boolean
  /** Erros da API, com as chaves de campo do item. */
  errors?: Record<string, string>
}

const props = withDefaults(defineProps<Props>(), { item: null, loading: false, errors: () => ({}) })

const emit = defineEmits<{
  'update:open': [value: boolean]
  'save': [item: PlanItemForm]
}>()

const procedures = useProcedures()

const draft = ref<PlanItemForm | null>(null)
const type = ref<PlanItemType>('fixed')
const search = ref('')
const results = ref<Procedure[]>([])
const isSearching = ref(false)
const localErrors = ref<Record<string, string>>({})

const isEdit = computed(() => !!props.item)
const title = computed(() => isEdit.value ? 'Editar item' : 'Adicionar item')
const shownErrors = computed(() => ({ ...props.errors, ...localErrors.value }))
// O Select não aceita item com valor vazio: um marcador faz o papel de "sem dentista próprio".
const PLAN_DENTIST = '__plan__'
const dentistValue = computed({
  get: () => draft.value?.dentist_id || PLAN_DENTIST,
  set: (v: string) => {
    if (draft.value) draft.value.dentist_id = v === PLAN_DENTIST ? '' : v
  }
})
const dentistItems = computed(() => [
  { value: PLAN_DENTIST, label: 'Dentista do plano' },
  ...props.professionals.map(p => ({ value: p.id, label: p.name }))
])
const typeOptions = [
  { value: 'fixed', label: 'Tratamento' },
  { value: 'maintenance', label: 'Manutenção' }
]

let timer: ReturnType<typeof setTimeout> | null = null
let controller: AbortController | null = null

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  draft.value = props.item ? { ...props.item } : null
  type.value = props.item?.item_type ?? 'fixed'
  search.value = ''
  results.value = []
  localErrors.value = {}
  if (!props.item) runSearch('')
}, { immediate: true })

watch(search, (q) => {
  if (timer) clearTimeout(timer)
  timer = setTimeout(() => runSearch(q), 250)
})

async function runSearch(q: string) {
  controller?.abort()
  const current = new AbortController()
  controller = current
  isSearching.value = true
  try {
    const res = await procedures.list({ q: q.trim(), categoryId: '', page: 1 }, current.signal)
    results.value = res.data
  } catch {
    if (!current.signal.aborted) results.value = []
  } finally {
    if (controller === current) isSearching.value = false
  }
}

function pick(p: Procedure) {
  draft.value = planItemFromProcedure(p, type.value)
}

function close() {
  emit('update:open', false)
}

function save() {
  if (!draft.value) return
  localErrors.value = itemFormErrors(draft.value)
  if (Object.keys(localErrors.value).length) return
  emit('save', { ...draft.value, tooth: draft.value.tooth.trim() })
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

        <div
          v-if="!draft"
          class="space-y-3"
        >
          <SegmentedControl
            v-model="type"
            :options="typeOptions"
          />
          <UInput
            v-model="search"
            icon="i-lucide-search"
            placeholder="Buscar procedimento no catálogo"
            autocomplete="off"
            class="w-full"
            data-testid="procedure-search"
          />
          <div class="max-h-72 overflow-y-auto -mx-1">
            <USkeleton
              v-if="isSearching && !results.length"
              class="h-12 w-full"
            />
            <p
              v-else-if="!results.length"
              class="text-body text-muted px-1 py-3"
            >
              Nenhum procedimento encontrado.
            </p>
            <button
              v-for="p in results"
              :key="p.id"
              type="button"
              class="w-full flex items-center justify-between gap-3 px-2 py-2 rounded-token-md text-left hover:bg-surface-muted"
              data-testid="procedure-option"
              @click="pick(p)"
            >
              <span class="text-ui text-default truncate">{{ p.name }}</span>
              <Money
                :cents="p.price_cents"
                class="text-body text-muted shrink-0"
              />
            </button>
          </div>
        </div>

        <form
          v-else
          id="plan-item-form"
          class="space-y-4"
          novalidate
          @submit.prevent="save"
        >
          <div class="flex items-center justify-between gap-3">
            <div class="min-w-0">
              <p class="text-ui text-default truncate">
                {{ draft.name }}
              </p>
              <p class="text-caption text-muted">
                {{ draft.item_type === 'fixed' ? 'Preço do catálogo' : 'Preço inicial da visita' }}:
                <Money :cents="draft.unit_price_cents" />
              </p>
            </div>
            <UButton
              v-if="!isEdit"
              variant="ghost"
              color="neutral"
              size="sm"
              @click="draft = null"
            >
              Trocar
            </UButton>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <UFormField
              label="Dente"
              name="tooth"
              hint="FDI, opcional"
              :error="shownErrors.tooth"
            >
              <UInput
                v-model="draft.tooth"
                maxlength="2"
                inputmode="numeric"
                placeholder="16"
                autocomplete="off"
                class="w-full"
              />
            </UFormField>
            <template v-if="draft.item_type === 'fixed'">
              <UFormField
                label="Sessões previstas"
                name="sessions"
                required
                :error="shownErrors.sessions"
              >
                <UInput
                  v-model.number="draft.sessions"
                  type="number"
                  min="1"
                  :max="MAX_SESSIONS"
                  class="w-full"
                  data-testid="item-sessions"
                />
              </UFormField>
              <UFormField
                label="Desconto (R$)"
                name="discount_cents"
                :error="shownErrors.discount_cents"
              >
                <UInput
                  v-model="draft.discount"
                  inputmode="decimal"
                  placeholder="0,00"
                  autocomplete="off"
                  class="w-full"
                />
              </UFormField>
            </template>
            <UFormField
              v-else
              label="Intervalo (dias)"
              name="interval_days"
              required
              :error="shownErrors.interval_days"
            >
              <UInput
                v-model.number="draft.interval_days"
                type="number"
                min="1"
                :max="MAX_INTERVAL_DAYS"
                class="w-full"
                data-testid="item-interval"
              />
            </UFormField>
          </div>

          <UFormField
            label="Dentista do item"
            name="dentist_id"
            hint="Opcional"
            :error="shownErrors.dentist_id"
          >
            <USelect
              v-model="dentistValue"
              :items="dentistItems"
              class="w-full"
            />
          </UFormField>

          <UFormField
            label="Descrição"
            name="description"
            hint="Opcional; vazio usa o nome do procedimento"
          >
            <UInput
              v-model="draft.description"
              maxlength="200"
              autocomplete="off"
              class="w-full"
            />
          </UFormField>

          <p
            v-if="draft.item_type === 'fixed'"
            class="text-body text-muted"
          >
            Total do item: <Money
              :cents="itemFormTotal(draft)"
              strong
            />
          </p>
          <p
            v-else
            class="text-body text-muted"
          >
            A manutenção não entra no total do orçamento: é cobrada a cada visita, pelo preço vigente.
          </p>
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
              v-if="draft"
              type="submit"
              form="plan-item-form"
              color="primary"
              :loading="loading"
              data-testid="save-item"
            >
              {{ isEdit ? 'Salvar' : 'Adicionar' }}
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
