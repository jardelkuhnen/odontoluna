<script setup lang="ts">
/**
 * Cadastro e edição de um membro da equipe. Sem `member`, cria (com senha
 * inicial); com `member`, edita. Erros de validação da API aparecem nos campos.
 */
import type { TeamMember } from '~/types/api'
import { ApiError } from '~/composables/useApi'

interface Props {
  open: boolean
  /** Membro em edição; null cria um novo. */
  member?: TeamMember | null
}

const props = withDefaults(defineProps<Props>(), {
  member: null
})

const emit = defineEmits<{
  'update:open': [value: boolean]
  'saved': [member: TeamMember]
}>()

const users = useUsers()
const toast = useToast()

const form = reactive(emptyTeamMemberForm())
const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

const isEdit = computed(() => !!props.member)
const title = computed(() => isEdit.value ? 'Editar membro' : 'Novo membro')

watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, props.member ? teamMemberToForm(props.member) : emptyTeamMemberForm())
  fieldErrors.value = {}
  formError.value = null
}, { immediate: true })

function close() {
  emit('update:open', false)
}

async function save() {
  fieldErrors.value = teamMemberFormErrors(form, !isEdit.value)
  formError.value = null
  if (Object.keys(fieldErrors.value).length) return
  isSubmitting.value = true
  try {
    const saved = props.member
      ? await users.update(props.member.id, formToTeamMemberInput(form))
      : await users.create(formToTeamMemberCreateInput(form))
    toast.add({ title: isEdit.value ? 'Membro atualizado' : 'Membro cadastrado', color: 'success' })
    close()
    emit('saved', saved)
  } catch (err) {
    if (!(err instanceof ApiError)) {
      toast.add({ title: 'Erro', description: 'Não foi possível salvar o membro.', color: 'error' })
      throw err
    }
    fieldErrors.value = err.fields
    // 403/5xx/rede já viram aviso no useApi; aqui fica o que é do formulário
    // (e-mail repetido, último administrador).
    if (!Object.keys(err.fields).length) formError.value = err.message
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
          id="team-member-form"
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
              autocomplete="off"
              class="w-full"
            />
          </UFormField>

          <UFormField
            label="E-mail"
            name="email"
            required
            :error="fieldErrors.email"
          >
            <UInput
              v-model="form.email"
              type="email"
              autocomplete="off"
              class="w-full"
            />
          </UFormField>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <UFormField
              label="Papel"
              name="role"
              required
              :error="fieldErrors.role"
            >
              <USelect
                v-model="form.role"
                :items="ROLE_OPTIONS"
                class="w-full"
              />
            </UFormField>
            <UFormField
              label="CRO"
              name="cro"
              :required="form.role === 'dentist'"
              :hint="form.role === 'dentist' ? undefined : 'Opcional'"
              :error="fieldErrors.cro"
            >
              <UInput
                v-model="form.cro"
                placeholder="SP-12345"
                class="w-full tnum"
              />
            </UFormField>
          </div>

          <UFormField
            v-if="!isEdit"
            label="Senha inicial"
            name="password"
            required
            :help="`Mínimo de ${PASSWORD_MIN} caracteres. Repasse ao membro para o primeiro acesso.`"
            :error="fieldErrors.password"
          >
            <UInput
              v-model="form.password"
              type="password"
              autocomplete="new-password"
              class="w-full"
            />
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
              form="team-member-form"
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
