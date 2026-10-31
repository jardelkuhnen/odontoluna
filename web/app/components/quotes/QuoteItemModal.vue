<script setup lang="ts">
/**
 * Adiciona um item do catálogo ao orçamento (busca, dente FDI, quantidade,
 * desconto) ou edita um item já incluído. Só devolve o item; quem grava é a
 * página.
 */
import type { Procedure } from '~/types/api'

interface Props {
  open: boolean
  /** Item em edição; null escolhe um procedimento novo. */
  item?: QuoteItemForm | null
}

const props = withDefaults(defineProps<Props>(), { item: null })

const emit = defineEmits<{
  'update:open': [value: boolean]
  'save': [item: QuoteItemForm]
}>()

const procedures = useProcedures()

const draft = ref<QuoteItemForm | null>(null)
const search = ref('')
const results = ref<Procedure[]>([])
const isSearching = ref(false)
const errors = ref<Record<string, string>>({})

const isEdit = computed(() => !!props.item)
const title = computed(() => isEdit.value ? 'Editar item' : 'Adicionar item')
const lineTotal = computed(() => draft.value ? itemFormLineTotal(draft.value) : 0)

let timer: ReturnType<typeof setTimeout> | null = null
let controller: AbortController | null = null

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  draft.value = props.item ? { ...props.item } : null
  search.value = ''
  results.value = []
  errors.value = {}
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
  draft.value = itemFromProcedure(p)
}

function close() {
  emit('update:open', false)
}

function save() {
  if (!draft.value) return
  const form: QuoteForm = {
    patient_id: '', dentist_id: 'x', valid_until: '', notes: '', discount: '', items: [draft.value]
  }
  const all = quoteFormErrors(form)
  // As chaves do item único são `items[0].*`.
  errors.value = Object.fromEntries(
    Object.entries(all).filter(([k]) => k.startsWith('items[0].')).map(([k, v]) => [k.slice(9), v])
  )
  if (Object.keys(errors.value).length) return
  emit('save', { ...draft.value, tooth: draft.value.tooth.trim() })
  close()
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
          id="quote-item-form"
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
                Preço do catálogo: <Money :cents="draft.unit_price_cents" />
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
              :error="errors.tooth"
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
            <UFormField
              label="Quantidade"
              name="quantity"
              required
              :error="errors.quantity"
            >
              <UInput
                v-model.number="draft.quantity"
                type="number"
                min="1"
                max="999"
                class="w-full"
              />
            </UFormField>
            <UFormField
              label="Desconto (R$)"
              name="discount_cents"
              :error="errors.discount_cents"
            >
              <UInput
                v-model="draft.discount"
                inputmode="decimal"
                placeholder="0,00"
                autocomplete="off"
                class="w-full"
              />
            </UFormField>
          </div>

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

          <p class="text-body text-muted">
            Total do item: <Money
              :cents="lineTotal"
              strong
            />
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
              form="quote-item-form"
              color="primary"
            >
              {{ isEdit ? 'Aplicar' : 'Adicionar' }}
            </UButton>
          </div>
        </template>
      </UCard>
    </template>
  </UModal>
</template>
