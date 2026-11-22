<script setup lang="ts">
/**
 * Nota da visita da consulta: lê e grava o texto. Só admin e dentista
 * (a API devolve 403 à recepção; quem chama esconde o painel).
 */
import type { VisitNote } from '~/types/api'
import { ApiError } from '~/composables/useApi'

const props = defineProps<{ appointmentId: string }>()

const notes = useVisitNotes()
const toast = useToast()

const note = ref<VisitNote | null>(null)
const body = ref('')
const error = ref<string | null>(null)
const isLoading = ref(true)
const isSaving = ref(false)

/** Texto novo ainda não gravado; em branco não conta (a API recusa nota vazia). */
const isDirty = computed(() => body.value !== (note.value?.body ?? '') && body.value.trim().length > 0)

async function load() {
  isLoading.value = true
  try {
    note.value = await notes.get(props.appointmentId)
    body.value = note.value?.body ?? ''
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
  } finally {
    isLoading.value = false
  }
}

/**
 * Grava a nota; false quando a validação ou a API recusam (o erro fica no
 * campo). `notify: false` quando o AppointmentModal grava junto com a
 * consulta e mostra um aviso só.
 */
async function save({ notify = true } = {}): Promise<boolean> {
  error.value = visitNoteError(body.value)
  if (error.value) return false
  isSaving.value = true
  try {
    note.value = await notes.save(props.appointmentId, body.value)
    body.value = note.value.body
    if (notify) toast.add({ title: 'Nota salva', color: 'success' })
    return true
  } catch (err) {
    if (!(err instanceof ApiError)) throw err
    error.value = err.fields.body ?? err.message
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

defineExpose({ isDirty, saveIfDirty })

watch(() => props.appointmentId, load, { immediate: true })
</script>

<template>
  <section
    class="space-y-3"
    data-testid="visit-note-panel"
  >
    <h3 class="text-caption uppercase tracking-wide text-subtle">
      Nota da visita
    </h3>
    <USkeleton
      v-if="isLoading"
      class="h-24 w-full"
    />
    <template v-else>
      <UFormField
        name="body"
        :error="error ?? undefined"
      >
        <UTextarea
          v-model="body"
          :rows="4"
          :maxlength="NOTE_MAX_LENGTH"
          placeholder="Queixa, procedimentos realizados, orientações"
          aria-label="Nota da visita"
          class="w-full"
        />
      </UFormField>
      <div class="flex items-center justify-between gap-3">
        <span
          v-if="note"
          class="text-caption text-muted"
        >
          {{ note.author_name ?? 'Autor removido' }} · {{ formatDateTime(note.updated_at) }}
        </span>
        <span v-else />
        <UButton
          size="sm"
          variant="soft"
          color="primary"
          icon="i-lucide-save"
          :loading="isSaving"
          :disabled="!isDirty"
          @click="save()"
        >
          Salvar nota
        </UButton>
      </div>
    </template>
  </section>
</template>
