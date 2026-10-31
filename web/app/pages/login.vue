<script setup lang="ts">
definePageMeta({
  layout: 'guest',
  public: true
})

useSeoMeta({ title: 'Entrar · OdontoLuna' })

const auth = useAuth()
const route = useRoute()

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

const isLoading = ref(false)
const formState = reactive({
  email: '',
  password: ''
})
const errorMessage = ref('')
const emailError = ref('')
const passwordError = ref('')

function validate(): boolean {
  emailError.value = ''
  passwordError.value = ''

  const email = formState.email.trim()
  if (!email) {
    emailError.value = 'Informe o e-mail'
  } else if (!EMAIL_RE.test(email)) {
    emailError.value = 'E-mail inválido'
  }

  if (!formState.password) {
    passwordError.value = 'Informe a senha'
  }

  return !emailError.value && !passwordError.value
}

// Volta para a página pedida antes do login; só caminhos internos.
function redirectTarget(): string {
  const target = route.query.redirect
  return typeof target === 'string' && target.startsWith('/') && !target.startsWith('//') ? target : '/'
}

async function onSubmit() {
  errorMessage.value = ''
  if (!validate()) return

  isLoading.value = true
  try {
    await auth.login(formState.email.trim(), formState.password)
    await navigateTo(redirectTarget())
  } catch (error: unknown) {
    // As mensagens da API já vêm em pt-BR (credenciais, usuário inativo...).
    errorMessage.value = toApiError(error).message
  } finally {
    isLoading.value = false
  }
}

watch(() => formState.email, () => {
  if (emailError.value) emailError.value = ''
  if (errorMessage.value) errorMessage.value = ''
})
watch(() => formState.password, () => {
  if (passwordError.value) passwordError.value = ''
  if (errorMessage.value) errorMessage.value = ''
})
</script>

<template>
  <div class="w-full max-w-[400px] p-6">
    <div class="text-center mb-6">
      <img
        src="/brand/logo.png"
        alt=""
        width="56"
        height="56"
        class="mx-auto mb-3"
      >
      <h1 class="text-h1 text-default">
        OdontoLuna
      </h1>
      <p class="text-caption text-muted mt-1">
        Gestão para clínicas odontológicas
      </p>
    </div>

    <UCard>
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

        <UFormField
          label="E-mail"
          name="email"
          :error="emailError || undefined"
        >
          <UInput
            v-model="formState.email"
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
          name="password"
          :error="passwordError || undefined"
        >
          <UInput
            v-model="formState.password"
            type="password"
            class="w-full"
            icon="i-lucide-lock"
            autocomplete="current-password"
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
          Entrar
        </UButton>

        <p class="text-center text-caption">
          <ULink
            to="/forgot-password"
            class="text-muted hover:text-default"
          >
            Esqueci minha senha
          </ULink>
        </p>
      </form>
    </UCard>

    <p class="text-center text-caption text-muted mt-4">
      Ainda não tem conta?
      <ULink
        to="/signup"
        class="text-primary font-medium"
      >
        Criar conta
      </ULink>
    </p>

    <p class="text-center text-caption text-subtle mt-6">
      &copy; {{ new Date().getFullYear() }} OdontoLuna
    </p>
  </div>
</template>
