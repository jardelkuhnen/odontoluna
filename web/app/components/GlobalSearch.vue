<script setup lang="ts">
/**
 * Busca global (⌘K / Ctrl+K): paciente por nome ou CPF, telas e ações. Só
 * mostra telas e ações que o papel pode abrir. Pacientes vêm de
 * `GET /patients?q=` (mesmo endpoint da lista); o CPF aparece mascarado e o
 * telefone não aparece.
 *
 * Compõe UModal + UCommandPalette, as peças do `DashboardSearch` do Nuxt UI,
 * porque o atalho dele é fixo (`meta_k`: só ⌘ no Mac, só Ctrl fora dele) e
 * intercepta até em campos de texto; aqui os dois valem em qualquer sistema.
 */
import type { CommandPaletteGroup, CommandPaletteItem } from '@nuxt/ui'
import type { Patient } from '~/types/api'
import { isSearchShortcut, PALETTE_ACTIONS, PALETTE_SCREENS } from '~/utils/globalSearch'
import { visibleTo } from '~/utils/navigation'
import type { NavItem } from '~/utils/navigation'

const MIN_CHARS = 2
const DEBOUNCE_MS = 300
const RESULT_LIMIT = 8
// O UCommandPalette corta cada grupo em 12 itens por padrão; sem isto as
// últimas telas ficariam escondidas até a pessoa digitar.
const FUSE = { resultLimit: PALETTE_SCREENS.length }

const auth = useAuth()
const patientsApi = usePatients()

const open = ref(false)
const searchTerm = ref('')
const status = ref<'idle' | 'loading' | 'done' | 'error'>('idle')
const patients = ref<Patient[]>([])

let timer: ReturnType<typeof setTimeout> | null = null
let controller: AbortController | null = null

function cancelSearch() {
  if (timer) clearTimeout(timer)
  controller?.abort()
}

// Cada digitação descarta o resultado anterior: Enter logo depois de digitar
// nunca abre um paciente de outro termo.
watch(searchTerm, (value) => {
  cancelSearch()
  patients.value = []
  const q = value.trim()
  if (q.length < MIN_CHARS) {
    status.value = 'idle'
    return
  }
  status.value = 'loading'
  timer = setTimeout(() => search(q), DEBOUNCE_MS)
})

async function search(q: string) {
  const current = new AbortController()
  controller = current
  try {
    const res = await patientsApi.list({ q, archived: false, page: 1, pageSize: RESULT_LIMIT }, current.signal)
    if (current.signal.aborted) return
    patients.value = res.data
    status.value = 'done'
  } catch {
    if (current.signal.aborted) return
    status.value = 'error'
  }
}

watch(open, (isOpen) => {
  if (!isOpen) searchTerm.value = ''
})

function linkItem(link: NavItem): CommandPaletteItem {
  return {
    label: link.label,
    icon: link.icon,
    onSelect: () => {
      navigateTo(link.to)
    }
  }
}

function patientItem(p: Patient): CommandPaletteItem {
  return {
    label: patientDisplayName(p),
    description: maskCPF(p.cpf) || undefined,
    icon: 'i-lucide-user',
    onSelect: () => {
      navigateTo(`/patients/${p.id}`)
    }
  }
}

const groups = computed<CommandPaletteGroup[]>(() => {
  const role = auth.user.value?.role
  const out: CommandPaletteGroup[] = []
  if (status.value === 'error') {
    out.push({
      id: 'patients',
      label: 'Pacientes',
      ignoreFilter: true,
      items: [{ label: 'Não foi possível buscar pacientes. Tente novamente.', icon: 'i-lucide-triangle-alert', disabled: true }]
    })
  } else if (patients.value.length) {
    out.push({ id: 'patients', label: 'Pacientes', ignoreFilter: true, items: patients.value.map(patientItem) })
  }
  out.push({ id: 'actions', label: 'Ações', items: visibleTo(PALETTE_ACTIONS, role).map(linkItem) })
  out.push({ id: 'screens', label: 'Telas', items: visibleTo(PALETTE_SCREENS, role).map(linkItem) })
  return out
})

function onPicked(item: CommandPaletteItem | undefined) {
  if (item?.disabled) return
  open.value = false
}

function onKeydown(e: KeyboardEvent) {
  if (!isSearchShortcut(e)) return
  e.preventDefault()
  open.value = true
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  cancelSearch()
})
</script>

<template>
  <UModal
    v-model:open="open"
    title="Busca global"
    description="Busque pacientes por nome ou CPF, abra telas e inicie ações."
    class="sm:max-w-2xl h-full sm:h-[28rem]"
  >
    <template #content>
      <UCommandPalette
        v-model:search-term="searchTerm"
        :groups="groups"
        :loading="status === 'loading'"
        placeholder="Buscar paciente (nome ou CPF), tela ou ação..."
        :fuse="FUSE"
        preserve-group-order
        close
        @update:model-value="onPicked"
        @update:open="open = $event"
      >
        <template #empty>
          <span v-if="status === 'loading'">Buscando pacientes...</span>
          <span v-else>Nenhum resultado para “{{ searchTerm.trim() }}”.</span>
        </template>
      </UCommandPalette>
    </template>
  </UModal>
</template>
