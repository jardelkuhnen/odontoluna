<script setup lang="ts">
import type { DocumentType } from '~/types/api'

definePageMeta({
  layout: 'guest',
  public: true
})

useSeoMeta({ title: 'Criar conta · OdontoLuna' })

const { signup, resendVerification } = useSignup()
const toast = useToast()

const documentTypes: { value: DocumentType, label: string }[] = [
  { value: 'cnpj', label: 'CNPJ' },
  { value: 'cpf', label: 'CPF' }
]

const form = reactive<SignupForm>({
  tradeName: '',
  documentType: 'cnpj',
  document: '',
  name: '',
  email: '',
  password: '',
  passwordConfirm: ''
})

const errors = ref<FieldErrors>({})
const errorMessage = ref('')
const isLoading = ref(false)
// E-mail para o qual o link de confirmação foi enviado; com ele, a tela
// troca o formulário pelo aviso de "confira sua caixa de entrada".
const sentTo = ref('')
const isResending = ref(false)
const resendError = ref('')

const documentPlaceholder = computed(() =>
  form.documentType === 'cnpj' ? '00.000.000/0000-00' : '000.000.000-00')

async function onSubmit() {
  errorMessage.value = ''
  errors.value = validateSignup(form)
  if (Object.keys(errors.value).length) return

  isLoading.value = true
  try {
    const result = await signup(form)
    sentTo.value = result.admin.email
  } catch (error: unknown) {
    const err = toApiError(error)
    errors.value = signupFieldErrors(err)
    // Sem campo para mostrar, o erro vai para o topo do formulário.
    if (!Object.keys(errors.value).length) errorMessage.value = err.message
  } finally {
    isLoading.value = false
  }
}

async function onResend() {
  resendError.value = ''
  isResending.value = true
  try {
    await resendVerification(sentTo.value)
    toast.add({ title: 'E-mail reenviado', description: `Enviamos um novo link para ${sentTo.value}.`, color: 'success' })
  } catch (error: unknown) {
    resendError.value = toApiError(error).message
  } finally {
    isResending.value = false
  }
}

// Erro some quando o campo muda.
const fieldSources: Record<string, () => unknown> = {
  'clinic.trade_name': () => form.tradeName,
  'clinic.document': () => [form.documentType, form.document],
  'clinic.document_type': () => form.documentType,
  'admin.name': () => form.name,
  'admin.email': () => form.email,
  'admin.password': () => form.password,
  'password_confirm': () => form.passwordConfirm
}
for (const [field, source] of Object.entries(fieldSources)) {
  watch(source, () => {
    errorMessage.value = ''
    if (!errors.value[field]) return
    const { [field]: _, ...rest } = errors.value
    errors.value = rest
  })
}
</script>

<template>
  <div class="w-full max-w-[440px] p-6">
    <div class="text-center mb-6">
      <img
        src="/brand/logo.png"
        alt=""
        width="56"
        height="56"
        class="mx-auto mb-3"
      >
      <h1 class="text-h1 text-default">
        Criar conta
      </h1>
      <p class="text-caption text-muted mt-1">
        Cadastre sua clínica no OdontoLuna
      </p>
    </div>

    <UCard v-if="sentTo">
      <div class="space-y-4 text-center">
        <UIcon
          name="i-lucide-mail-check"
          class="w-10 h-10 mx-auto"
          :style="{ color: 'var(--color-success-accent)' }"
        />
        <h2 class="text-h2 text-default">
          Confirme seu e-mail
        </h2>
        <p class="text-body text-muted">
          Enviamos um link de confirmação para
          <strong class="text-default">{{ sentTo }}</strong>.
          Abra o e-mail e clique no link para ativar sua conta.
        </p>
        <div
          v-if="resendError"
          class="alert-surface-danger rounded-token-md px-3 py-2 flex items-start gap-2 text-left"
          role="alert"
        >
          <UIcon
            name="i-lucide-circle-alert"
            class="w-4 h-4 mt-0.5 shrink-0"
            :style="{ color: 'var(--color-danger-accent)' }"
          />
          <span class="text-body">
            {{ resendError }}
          </span>
        </div>
        <UButton
          color="neutral"
          variant="ghost"
          block
          :loading="isResending"
          :disabled="isResending"
          @click="onResend"
        >
          Reenviar e-mail
        </UButton>
        <UButton
          to="/login"
          color="primary"
          variant="soft"
          block
        >
          Ir para o login
        </UButton>
      </div>
    </UCard>

    <UCard v-else>
      <form
        class="space-y-4"
        novalidate
        @submit.prevent="onSubmit"
      >
        <!-- Erro em tom suave (docs/design-system.md §2.4) -->
        <div
          v-if="errorMessage"
          class="alert-surface-danger rounded-token-md px-3 py-2 flex items-start gap-2"
          role="alert"
        >
          <UIcon
            name="i-lucide-circle-alert"
            class="w-4 h-4 mt-0.5 shrink-0"
            :style="{ color: 'var(--color-danger-accent)' }"
          />
          <span class="text-body">
            {{ errorMessage }}
          </span>
        </div>

        <p class="text-caption text-muted font-medium">
          Clínica
        </p>

        <UFormField
          label="Nome da clínica"
          name="clinic.trade_name"
          :error="errors['clinic.trade_name'] || undefined"
        >
          <UInput
            v-model="form.tradeName"
            class="w-full"
            icon="i-lucide-building-2"
            autocomplete="organization"
            :disabled="isLoading"
          />
        </UFormField>

        <UFormField
          label="Documento"
          name="clinic.document"
          :error="errors['clinic.document'] || errors['clinic.document_type'] || undefined"
        >
          <div class="flex gap-2">
            <SegmentedControl
              :model-value="form.documentType"
              :options="documentTypes"
              size="md"
              @update:model-value="form.documentType = $event as DocumentType"
            />
            <UInput
              v-model="form.document"
              class="flex-1 min-w-0"
              aria-label="Número do documento"
              :placeholder="documentPlaceholder"
              :disabled="isLoading"
            />
          </div>
        </UFormField>

        <p class="text-caption text-muted font-medium pt-2">
          Administrador
        </p>

        <UFormField
          label="Seu nome"
          name="admin.name"
          :error="errors['admin.name'] || undefined"
        >
          <UInput
            v-model="form.name"
            class="w-full"
            icon="i-lucide-user"
            autocomplete="name"
            :disabled="isLoading"
          />
        </UFormField>

        <UFormField
          label="E-mail"
          name="admin.email"
          :error="errors['admin.email'] || undefined"
        >
          <UInput
            v-model="form.email"
            type="email"
            class="w-full"
            placeholder="voce@clinica.com.br"
            icon="i-lucide-mail"
            autocomplete="email"
            :disabled="isLoading"
          />
        </UFormField>

        <UFormField
          label="Senha"
          name="admin.password"
          help="Mínimo de 8 caracteres"
          :error="errors['admin.password'] || undefined"
        >
          <UInput
            v-model="form.password"
            type="password"
            class="w-full"
            icon="i-lucide-lock"
            autocomplete="new-password"
            :disabled="isLoading"
          />
        </UFormField>

        <UFormField
          label="Confirmar senha"
          name="password_confirm"
          :error="errors.password_confirm || undefined"
        >
          <UInput
            v-model="form.passwordConfirm"
            type="password"
            class="w-full"
            icon="i-lucide-lock"
            autocomplete="new-password"
            :disabled="isLoading"
          />
        </UFormField>

        <UButton
          type="submit"
          color="primary"
          variant="soft"
          block
          :loading="isLoading"
          :disabled="isLoading"
        >
          Criar conta
        </UButton>
      </form>
    </UCard>

    <p class="text-center text-caption text-muted mt-4">
      Já tem conta?
      <ULink
        to="/login"
        class="text-primary font-medium"
      >
        Entrar
      </ULink>
    </p>

    <p class="text-center text-caption text-subtle mt-6">
      &copy; {{ new Date().getFullYear() }} OdontoLuna
    </p>
  </div>
</template>
