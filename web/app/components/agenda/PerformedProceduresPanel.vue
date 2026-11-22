<script setup lang="ts">
/**
 * "Procedimentos realizados" na consulta: o que foi feito, que serve de base
 * para a baixa de estoque ao concluir. As linhas do plano (sessões) são só
 * leitura aqui; as lançadas à mão podem ser trocadas até a consulta
 * concluir. Admin, dentista e recepção usam.
 */
import type { Appointment, PerformedProcedure, Procedure } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ appointment: Pick<Appointment, 'id' | 'status'> }>()

const appointments = useAppointments()
const procedures = useProcedures()
const toast = useToast()

interface ManualRow {
  procedure_id: string
  name: string
  quantity: string
}

const planRows = ref<PerformedProcedure[]>([])
const manual = ref<ManualRow[]>([])
const isLoading = ref(true)
const isSaving = ref(false)
const error = ref<string | null>(null)
const rowErrors = ref<Record<number, string>>({})
const dirty = ref(false)

const search = ref('')
const results = ref<Procedure[]>([])
const isSearching = ref(false)
const searchOpen = ref(false)
const searchRoot = ref<HTMLElement | null>(null)
const listRef = ref<HTMLElement | null>(null)

const eligible = computed(() => ['checked_in', 'in_treatment', 'completed'].includes(props.appointment.status))
const editable = computed(() => props.appointment.status !== 'completed')
/** Lista na tela diferente da gravada (só conta enquanto ainda pode ser salva). */
const isDirty = computed(() => dirty.value && eligible.value && editable.value)

/**
 * Lê a lista gravada. Com `refresh` (sessão do plano registrada ou desfeita
 * no PlanSessionPanel) não mostra o esqueleto e, se houver edição pendente,
 * só troca as linhas do plano: as manuais não salvas continuam na tela.
 */
async function load({ refresh = false } = {}) {
  if (!refresh) isLoading.value = true
  error.value = null
  try {
    const all = await appointments.performed(props.appointment.id)
    planRows.value = all.filter(p => p.plan_item_id)
    if (refresh && dirty.value) return
    manual.value = all.filter(p => !p.plan_item_id).map(p => ({
      procedure_id: p.procedure_id, name: p.procedure_name, quantity: quantityToInput(p.quantity)
    }))
    dirty.value = false
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    error.value = err.message || 'Não foi possível carregar os procedimentos.'
  } finally {
    isLoading.value = false
  }
}

let timer: ReturnType<typeof setTimeout> | null = null
let controller: AbortController | null = null

async function fetchCatalog(q: string) {
  controller?.abort()
  const current = new AbortController()
  controller = current
  isSearching.value = true
  try {
    results.value = (await procedures.list({ q, categoryId: '', page: 1 }, current.signal)).data
  } catch (err) {
    if (current.signal.aborted) return
    results.value = []
    toast.add({
      title: 'Não foi possível carregar o catálogo',
      description: err instanceof ApiError ? err.message : undefined,
      color: 'error'
    })
  } finally {
    if (controller === current) isSearching.value = false
  }
  // No celular o teclado cobre o fim do modal: traz a lista para a área visível.
  await nextTick()
  listRef.value?.scrollIntoView?.({ block: 'nearest' })
}

function openSearch() {
  if (searchOpen.value) return
  searchOpen.value = true
  fetchCatalog(search.value.trim())
}

function closeSearch() {
  searchOpen.value = false
  if (timer) clearTimeout(timer)
  controller?.abort()
  isSearching.value = false
  results.value = []
}

watch(search, (q) => {
  if (!searchOpen.value) return
  if (timer) clearTimeout(timer)
  isSearching.value = true
  timer = setTimeout(() => fetchCatalog(q.trim()), 250)
})

function onPointerDown(e: PointerEvent) {
  if (searchOpen.value && !searchRoot.value?.contains(e.target as Node)) closeSearch()
}
onMounted(() => document.addEventListener('pointerdown', onPointerDown))
onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onPointerDown)
  if (timer) clearTimeout(timer)
  controller?.abort()
})

function add(p: Procedure) {
  manual.value.push({ procedure_id: p.id, name: p.name, quantity: '1' })
  dirty.value = true
  search.value = ''
  closeSearch()
}

function remove(index: number) {
  manual.value.splice(index, 1)
  rowErrors.value = {}
  dirty.value = true
}

/**
 * Grava as linhas manuais; false quando a validação ou a API recusam (o erro
 * fica no painel). `notify: false` quando o AppointmentModal grava junto com
 * a consulta e mostra um aviso só.
 */
async function save({ notify = true } = {}): Promise<boolean> {
  const errors: Record<number, string> = {}
  manual.value.forEach((r, i) => {
    const q = parseQuantity(r.quantity, 2)
    if (q === null || q <= 0) errors[i] = 'Informe uma quantidade maior que zero, com até 2 casas'
  })
  rowErrors.value = errors
  error.value = null
  if (Object.keys(errors).length) return false
  isSaving.value = true
  try {
    await appointments.savePerformed(props.appointment.id, manual.value.map(r => ({
      procedure_id: r.procedure_id, quantity: parseQuantity(r.quantity, 2) ?? 0
    })))
    if (notify) toast.add({ title: 'Procedimentos salvos', color: 'success' })
    await load()
    return true
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    error.value = err.message
    return false
  } finally {
    isSaving.value = false
  }
}

/**
 * Usado pelo AppointmentModal ("Salvar", "Concluir", sair pelos links): sem
 * pendência, não chama a API; sem aviso próprio, quem chama avisa.
 */
async function saveIfDirty(): Promise<boolean> {
  return isDirty.value ? await save({ notify: false }) : true
}

/** Usado pelo AppointmentModal quando o PlanSessionPanel muda uma sessão. */
const reload = () => load({ refresh: true })

defineExpose({ isDirty, saveIfDirty, reload })

watch(() => [props.appointment.id, props.appointment.status] as const, () => {
  if (eligible.value) load()
}, { immediate: true })
</script>

<template>
  <section
    v-if="eligible"
    class="space-y-3"
    data-testid="performed-procedures"
  >
    <h3 class="text-caption uppercase tracking-wide text-subtle">
      Procedimentos realizados
    </h3>
    <UAlert
      v-if="error"
      color="error"
      variant="soft"
      icon="i-lucide-alert-circle"
      :description="error"
    />
    <USkeleton
      v-if="isLoading"
      class="h-10 w-full"
    />
    <template v-else>
      <p
        v-if="!planRows.length && !manual.length"
        class="text-body text-muted"
      >
        Nenhum procedimento lançado. {{ editable ? 'Adicione o que foi feito para a baixa de estoque.' : '' }}
      </p>

      <ul
        v-if="planRows.length || manual.length"
        class="divide-y divide-[var(--color-border)]"
      >
        <li
          v-for="p in planRows"
          :key="p.id"
          class="py-2 flex items-center justify-between gap-3"
          data-testid="performed-plan-row"
        >
          <span class="text-body text-default truncate">{{ p.procedure_name }}</span>
          <span class="text-caption text-muted shrink-0">
            <span class="tnum">{{ formatQuantity(p.quantity) }}×</span> · sessão do plano
          </span>
        </li>
        <li
          v-for="(r, i) in manual"
          :key="`${r.procedure_id}-${i}`"
          class="py-2 flex items-start gap-2"
          data-testid="performed-row"
        >
          <span class="flex-1 min-w-0 pt-1.5 text-body text-default truncate">{{ r.name }}</span>
          <template v-if="editable">
            <UFormField
              :error="rowErrors[i]"
              class="w-24"
            >
              <UInput
                v-model="r.quantity"
                inputmode="decimal"
                autocomplete="off"
                :aria-label="`Quantidade de ${r.name}`"
                data-testid="performed-quantity"
                @update:model-value="dirty = true"
              />
            </UFormField>
            <UButton
              variant="ghost"
              color="neutral"
              size="xs"
              icon="i-lucide-trash-2"
              :aria-label="`Remover ${r.name}`"
              @click="remove(i)"
            />
          </template>
          <span
            v-else
            class="pt-1.5 text-caption text-muted tnum shrink-0"
          >{{ formatQuantity(parseQuantity(r.quantity) ?? 0) }}×</span>
        </li>
      </ul>

      <template v-if="editable">
        <div
          ref="searchRoot"
          class="space-y-1"
        >
          <UInput
            v-model="search"
            icon="i-lucide-search"
            placeholder="Adicionar procedimento do catálogo"
            autocomplete="off"
            class="w-full"
            data-testid="performed-search"
            @focus="openSearch"
            @click="openSearch"
            @keydown.esc="closeSearch"
          />
          <div
            v-if="searchOpen"
            ref="listRef"
            class="max-h-48 overflow-y-auto -mx-1"
            data-testid="performed-list"
          >
            <p
              v-if="isSearching"
              class="text-body text-muted px-2 py-2"
              data-testid="performed-loading"
            >
              Carregando…
            </p>
            <p
              v-else-if="!results.length"
              class="text-body text-muted px-2 py-2"
            >
              Nenhum procedimento encontrado.
            </p>
            <template v-else>
              <button
                v-for="p in results"
                :key="p.id"
                type="button"
                class="w-full text-left px-2 py-2 rounded-token-md text-ui text-default hover:bg-surface-muted"
                data-testid="performed-option"
                @click="add(p)"
              >
                {{ p.name }}
              </button>
            </template>
          </div>
        </div>
        <div
          v-if="dirty"
          class="flex justify-end"
        >
          <UButton
            size="sm"
            color="primary"
            variant="soft"
            :loading="isSaving"
            data-testid="performed-save"
            @click="save()"
          >
            Salvar procedimentos
          </UButton>
        </div>
      </template>
    </template>
  </section>
</template>
