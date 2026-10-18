<script setup lang="ts">
/**
 * PatientSearch — campo de busca com lista de pacientes ativos para
 * escolher um (agenda, orçamentos). Busca por nome, CPF ou telefone a
 * partir de 2 caracteres; teclado: ↑ ↓ Enter Esc.
 */
import type { Patient } from '~/types/api'

const props = defineProps<{
  modelValue?: Patient | null
  placeholder?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [patient: Patient | null]
}>()

const MIN_CHARS = 2
const patientsApi = usePatients()

const searchQuery = ref('')
const isOpen = ref(false)
const isLoading = ref(false)
const results = ref<Patient[]>([])
const highlightedIndex = ref(-1)
const listId = useId()

let searchTimeout: ReturnType<typeof setTimeout> | null = null
let controller: AbortController | null = null

const selectedLabel = computed(() => props.modelValue ? patientDisplayName(props.modelValue) : '')

watch(searchQuery, (val) => {
  if (searchTimeout) clearTimeout(searchTimeout)
  // Texto igual ao do selecionado não é uma busca nova.
  if (val.trim().length < MIN_CHARS || (props.modelValue && val === selectedLabel.value)) {
    results.value = []
    return
  }
  searchTimeout = setTimeout(() => search(val), 300)
})

async function search(q: string) {
  controller?.abort()
  const current = new AbortController()
  controller = current
  isLoading.value = true
  try {
    const res = await patientsApi.list({ q: q.trim(), archived: false, page: 1, pageSize: 10 }, current.signal)
    results.value = res.data
  } catch {
    if (!current.signal.aborted) results.value = []
  } finally {
    if (controller === current) isLoading.value = false
  }
}

function select(patient: Patient) {
  emit('update:modelValue', patient)
  searchQuery.value = patientDisplayName(patient)
  results.value = []
  isOpen.value = false
}

function clear() {
  emit('update:modelValue', null)
  searchQuery.value = ''
  results.value = []
}

watch(() => props.modelValue, (patient) => {
  searchQuery.value = patient ? patientDisplayName(patient) : ''
}, { immediate: true })

onBeforeUnmount(() => {
  if (searchTimeout) clearTimeout(searchTimeout)
  controller?.abort()
})

function onFocus() {
  isOpen.value = true
}

function onBlur() {
  // Espera o clique no resultado antes de fechar.
  setTimeout(() => {
    isOpen.value = false
    highlightedIndex.value = -1
  }, 200)
}

function onKeydown(event: KeyboardEvent) {
  if (!isOpen.value || !results.value.length) return
  switch (event.key) {
    case 'ArrowDown':
      event.preventDefault()
      highlightedIndex.value = Math.min(highlightedIndex.value + 1, results.value.length - 1)
      break
    case 'ArrowUp':
      event.preventDefault()
      highlightedIndex.value = Math.max(highlightedIndex.value - 1, 0)
      break
    case 'Enter': {
      event.preventDefault()
      const patient = results.value[highlightedIndex.value]
      if (patient) select(patient)
      break
    }
    case 'Escape':
      event.preventDefault()
      isOpen.value = false
      highlightedIndex.value = -1
      break
  }
}

watch(results, () => {
  highlightedIndex.value = -1
})

const showPanel = computed(() =>
  isOpen.value && searchQuery.value.trim().length >= MIN_CHARS && searchQuery.value !== selectedLabel.value
)
</script>

<template>
  <div class="relative">
    <UInput
      v-model="searchQuery"
      :placeholder="placeholder || 'Buscar paciente por nome, CPF ou telefone'"
      icon="i-lucide-search"
      :loading="isLoading"
      role="combobox"
      :aria-expanded="showPanel"
      :aria-controls="listId"
      autocomplete="off"
      class="w-full"
      @focus="onFocus"
      @blur="onBlur"
      @keydown="onKeydown"
    >
      <template
        v-if="modelValue"
        #trailing
      >
        <UButton
          variant="ghost"
          color="neutral"
          icon="i-lucide-x"
          size="xs"
          class="-mr-2"
          aria-label="Limpar paciente"
          @click.stop="clear"
        />
      </template>
    </UInput>

    <div
      v-if="showPanel"
      :id="listId"
      role="listbox"
      class="absolute z-50 w-full mt-1 bg-surface border border-subtle rounded-token-md shadow-token-md max-h-60 overflow-auto"
    >
      <div
        v-if="isLoading && !results.length"
        class="p-3 text-center text-subtle"
      >
        <UIcon
          name="i-lucide-loader-2"
          class="w-5 h-5 animate-spin mx-auto"
        />
      </div>

      <div
        v-else-if="!results.length"
        class="p-3 text-center text-caption text-subtle"
      >
        Nenhum paciente encontrado
      </div>

      <div
        v-for="(patient, index) in results"
        :key="patient.id"
        role="option"
        :aria-selected="index === highlightedIndex"
        class="flex items-center gap-3 p-3 cursor-pointer transition-colors"
        :class="index === highlightedIndex
          ? 'bg-[var(--color-primary-soft)]'
          : 'hover:bg-surface-muted'"
        @mousedown.prevent="select(patient)"
        @mouseenter="highlightedIndex = index"
      >
        <UAvatar
          :text="patientInitials(patientDisplayName(patient))"
          size="sm"
        />
        <div class="min-w-0 flex-1">
          <p class="text-ui text-default truncate">
            {{ patientDisplayName(patient) }}
          </p>
          <p class="text-caption text-subtle truncate tnum">
            {{ [formatCPF(patient.cpf), formatPhone(patient.whatsapp || patient.phone)].filter(Boolean).join(' · ') || patient.email || '—' }}
          </p>
        </div>
      </div>
    </div>
  </div>
</template>
