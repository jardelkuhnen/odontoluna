<script setup lang="ts">
/**
 * Cadastro e edição de uma sala: nome e cor. Sem `room`, cria no fim da
 * lista; com `room`, edita mantendo a posição.
 */
import type { Room } from '~/types/api'
import { ApiError } from '~/composables/useApi'

interface Props {
  open: boolean
  /** Sala em edição; null cria uma nova. */
  room?: Room | null
}

const props = withDefaults(defineProps<Props>(), {
  room: null
})

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': [room: Room]
}>()

const rooms = useRooms()
const toast = useToast()

const form = reactive(emptyRoomForm())
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

const isEdit = computed(() => !!props.room)
const title = computed(() => isEdit.value ? 'Editar sala' : 'Nova sala')
// Cor fora da paleta (cadastrada pela API) continua selecionável.
const colors = computed<string[]>(() =>
  (ROOM_COLORS as readonly string[]).includes(form.color) ? [...ROOM_COLORS] : [...ROOM_COLORS, form.color]
)

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, props.room ? { name: props.room.name, color: props.room.color } : emptyRoomForm())
  fieldErrors.value = {}
  formError.value = null
}, { immediate: true })

function close() {
  emit('update:open', false)
}

async function save() {
  if (!form.name.trim()) {
    fieldErrors.value = { name: 'Campo obrigatório' }
    return
  }
  isSubmitting.value = true
  fieldErrors.value = {}
  formError.value = null
  try {
    const input = formToRoomInput(form, props.room)
    const saved = props.room
      ? await rooms.update(props.room.id, input)
      : await rooms.create(input)
    toast.add({ title: isEdit.value ? 'Sala atualizada' : 'Sala cadastrada', color: 'success' })
    close()
    emit('saved', saved)
  } catch (err) {
    if (!(err instanceof ApiError)) {
      toast.add({ title: 'Erro', description: 'Não foi possível salvar a sala.', color: 'error' })
      throw err
    }
    fieldErrors.value = err.fields
    // Nome repetido volta como 409, sem campo: mostra junto do nome.
    if (err.status === 409) fieldErrors.value = { name: err.message }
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
      <UCard :ui="{ root: 'w-full max-w-md' }">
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
          id="room-form"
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
              maxlength="50"
              placeholder="Consultório 1"
              autocomplete="off"
              class="w-full"
            />
          </UFormField>

          <UFormField
            label="Cor"
            name="color"
            :error="fieldErrors.color"
          >
            <div
              role="radiogroup"
              aria-label="Cor da sala"
              class="flex flex-wrap gap-2"
            >
              <button
                v-for="color in colors"
                :key="color"
                type="button"
                role="radio"
                :aria-checked="form.color === color"
                :aria-label="color"
                class="w-8 h-8 rounded-full ring-offset-2 ring-offset-[var(--color-surface)] transition-shadow duration-150"
                :class="form.color === color ? 'ring-2 ring-[var(--color-primary)]' : ''"
                :style="{ backgroundColor: color }"
                @click="form.color = color"
              />
            </div>
          </UFormField>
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
              form="room-form"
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
