<script setup lang="ts">
/**
 * Aba "Documentos" da ficha: lista, envio (clínico ou administrativo, com
 * progresso), visualizar/baixar por URL assinada e excluir (admin e dentista).
 * A recepção só enxerga e envia os administrativos; o backend garante isso.
 */
import type { DocumentCategory, PatientDocument } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ patientId: string }>()

const documents = useDocuments()
const auth = useAuth()
const toast = useToast()

const categories = computed(() => categoriesForRole(auth.user.value?.role))
const canDelete = computed(() => auth.hasRole(...DOCUMENT_DELETE_ROLES))

const page = ref(1)
const { data, status, refresh } = await useAsyncData(
  () => `patient:${props.patientId}:documents:${page.value}`,
  () => documents.list(props.patientId, page.value),
  { watch: [page] }
)
const items = computed(() => data.value?.data ?? [])
const total = computed(() => data.value?.meta.total ?? 0)

// --- Envio ----------------------------------------------------------------

const category = ref<DocumentCategory>(categories.value[0] ?? 'administrative')
const categoryOptions = computed(() =>
  categories.value.map(value => ({ value, label: CATEGORY_LABEL[value] }))
)
const fileInput = ref<HTMLInputElement | null>(null)
const uploading = ref<{ name: string, percent: number } | null>(null)
const uploadError = ref<string | null>(null)

async function onFilePicked(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return

  uploadError.value = documentFileError(file)
  if (uploadError.value) return

  uploading.value = { name: file.name, percent: 0 }
  try {
    await documents.upload(props.patientId, file, category.value, (percent) => {
      if (uploading.value) uploading.value.percent = percent
    })
    toast.add({ title: 'Documento enviado', color: 'success' })
    page.value = 1
    await refresh()
  } catch (err) {
    uploadError.value = err instanceof ApiError
      ? err.fields.size_bytes ?? err.fields.content_type ?? err.message
      : 'Não foi possível enviar o arquivo. Tente novamente.'
  } finally {
    uploading.value = null
  }
}

// --- Visualizar, baixar e excluir ------------------------------------------

const busyId = ref<string | null>(null)

function notifyError(err: unknown, fallback: string) {
  toast.add({
    title: 'Erro',
    description: err instanceof ApiError && err.status !== 0 && err.status < 500 && err.status !== 403
      ? err.message
      : err instanceof ApiError && err.status === 403
        ? 'Você não tem acesso a este documento.'
        : fallback,
    color: 'error'
  })
}

/** Abre o arquivo numa aba. A aba nasce antes do await para o Safari não bloqueá-la. */
async function view(doc: PatientDocument) {
  busyId.value = doc.id
  const tab = window.open('', '_blank')
  try {
    const url = await documents.downloadUrl(doc.id, 'inline')
    if (tab) {
      tab.opener = null
      tab.location.href = url
    } else {
      window.location.href = url
    }
  } catch (err) {
    tab?.close()
    notifyError(err, 'Não foi possível abrir o documento. Tente novamente.')
  } finally {
    busyId.value = null
  }
}

/**
 * Baixa o arquivo com o nome original. `a.download` é ignorado em URL de outra
 * origem, então o arquivo vem por fetch e o download parte de um blob local.
 */
async function download(doc: PatientDocument) {
  busyId.value = doc.id
  try {
    const url = await documents.downloadUrl(doc.id)
    const res = await fetch(url)
    if (!res.ok) throw new Error(`storage ${res.status}`)
    const blobUrl = URL.createObjectURL(await res.blob())
    const a = document.createElement('a')
    a.href = blobUrl
    a.download = doc.name
    a.click()
    setTimeout(() => URL.revokeObjectURL(blobUrl), 10_000)
  } catch (err) {
    notifyError(err, 'Não foi possível baixar o documento. Tente novamente.')
  } finally {
    busyId.value = null
  }
}

const toDelete = ref<PatientDocument | null>(null)
const isDeleting = ref(false)
const isDeleteOpen = computed({
  get: () => !!toDelete.value,
  set: (open) => {
    if (!open) toDelete.value = null
  }
})

async function confirmDelete() {
  if (!toDelete.value) return
  isDeleting.value = true
  try {
    await documents.remove(toDelete.value.id)
    toast.add({ title: 'Documento excluído', color: 'success' })
    toDelete.value = null
    if (items.value.length === 1 && page.value > 1) page.value -= 1
    else await refresh()
  } catch (err) {
    notifyError(err, 'Não foi possível excluir o documento. Tente novamente.')
  } finally {
    isDeleting.value = false
  }
}
</script>

<template>
  <SectionCard
    icon="i-lucide-folder-open"
    title="Documentos"
  >
    <div class="space-y-4">
      <div
        class="flex flex-wrap items-center gap-3"
        data-testid="document-upload"
      >
        <SegmentedControl
          v-if="categoryOptions.length > 1"
          v-model="category"
          :options="categoryOptions"
          size="sm"
        />
        <span
          v-else
          class="text-caption text-muted"
        >
          Documentos administrativos (RG, termos)
        </span>
        <UButton
          icon="i-lucide-upload"
          size="sm"
          :disabled="!!uploading"
          @click="fileInput?.click()"
        >
          Enviar documento
        </UButton>
        <input
          ref="fileInput"
          type="file"
          class="hidden"
          data-testid="document-file"
          :accept="DOCUMENT_ACCEPT"
          @change="onFilePicked"
        >
        <span class="text-caption text-muted">PDF, JPG, PNG ou HEIC, até 15 MB</span>
      </div>

      <div
        v-if="uploading"
        class="space-y-1"
        role="status"
      >
        <div class="text-caption text-muted truncate">
          Enviando {{ uploading.name }}… {{ uploading.percent }}%
        </div>
        <UProgress :model-value="uploading.percent" />
      </div>
      <p
        v-if="uploadError"
        class="alert-surface-danger rounded-token-md px-3 py-2 text-body"
        role="alert"
        data-testid="document-error"
      >
        {{ uploadError }}
      </p>

      <USkeleton
        v-if="status === 'pending' && !data"
        class="h-16 w-full"
      />
      <ul
        v-else-if="items.length"
        class="divide-y divide-default"
        data-testid="document-list"
      >
        <li
          v-for="doc in items"
          :key="doc.id"
          class="py-3 flex flex-wrap items-center justify-between gap-3"
        >
          <div class="min-w-0">
            <div class="text-ui truncate">
              {{ doc.name }}
            </div>
            <div class="text-caption text-muted tabular-nums">
              {{ doc.content_type.split('/')[1]?.toUpperCase() }} · {{ formatFileSize(doc.size_bytes) }}
              · enviado por {{ doc.uploaded_by_name }} em {{ formatDateTime(doc.created_at) }}
            </div>
          </div>
          <div class="flex items-center gap-2 shrink-0">
            <UBadge
              :color="doc.category === 'clinical' ? 'primary' : 'neutral'"
              variant="soft"
            >
              {{ CATEGORY_LABEL[doc.category] }}
            </UBadge>
            <UButton
              variant="ghost"
              color="neutral"
              size="sm"
              icon="i-lucide-eye"
              aria-label="Visualizar"
              :loading="busyId === doc.id"
              @click="view(doc)"
            />
            <UButton
              variant="ghost"
              color="neutral"
              size="sm"
              icon="i-lucide-download"
              aria-label="Baixar"
              :disabled="busyId === doc.id"
              @click="download(doc)"
            />
            <UButton
              v-if="canDelete"
              variant="ghost"
              color="error"
              size="sm"
              icon="i-lucide-trash-2"
              aria-label="Excluir"
              @click="toDelete = doc"
            />
          </div>
        </li>
      </ul>
      <p
        v-else
        class="text-body text-muted"
      >
        Nenhum documento enviado.
      </p>

      <PaginationBar
        v-model:page="page"
        :total-pages="Math.ceil(total / DOCUMENT_PAGE_SIZE)"
        :total="total"
        :page-size="DOCUMENT_PAGE_SIZE"
      />
    </div>

    <UModal
      v-model:open="isDeleteOpen"
      title="Excluir documento"
    >
      <template #content>
        <UCard>
          <template #header>
            <h2 class="text-h1 text-default">
              Excluir {{ toDelete?.name }}?
            </h2>
          </template>
          <p class="text-body text-muted">
            O documento sai da ficha do paciente. A exclusão fica registrada.
          </p>
          <template #footer>
            <div class="flex justify-end gap-3">
              <UButton
                variant="outline"
                color="neutral"
                @click="toDelete = null"
              >
                Cancelar
              </UButton>
              <UButton
                color="error"
                :loading="isDeleting"
                @click="confirmDelete"
              >
                Excluir
              </UButton>
            </div>
          </template>
        </UCard>
      </template>
    </UModal>
  </SectionCard>
</template>
