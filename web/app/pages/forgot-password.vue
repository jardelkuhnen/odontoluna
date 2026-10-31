<script setup lang="ts">
definePageMeta({
  layout: 'guest',
  public: true
})

useSeoMeta({ title: 'Esqueci a senha · OdontoLuna' })

const { forgotPassword } = useSignup()

const email = ref('')
const emailErr = ref('')
// Erro da API que não é do campo de e-mail.
const errorMessage = ref('')
const isLoading = ref(false)
const sent = ref(false)

async function onSubmit() {
  errorMessage.value = ''
  emailErr.value = emailError(email.value)
  if (emailErr.value) return
  isLoading.value = true
  try {
    await forgotPassword(email.value)
    sent.value = true
  } catch (error: unknown) {
    const { fields, message } = apiFormErrors(toApiError(error), ['email'])
    emailErr.value = fields.email ?? ''
    errorMessage.value = message
  } finally {
    isLoading.value = false
  }
}

watch(email, () => {
  emailErr.value = ''
  errorMessage.value = ''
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
        Esqueci a senha
      </h1>
      <p class="text-caption text-muted mt-1">
        Enviaremos um link para você criar uma senha nova
      </p>
    </div>

    <UCard>
      <div
        v-if="sent"
        class="space-y-4 text-center"
        role="status"
      >
        <UIcon
          name="i-lucide-mail-check"
          class="w-10 h-10 mx-auto"
          :style="{ color: 'var(--color-success-accent)' }"
        />
        <p class="text-body text-muted">
          Se houver uma conta para
          <strong class="text-default">{{ email.trim() }}</strong>,
          você vai receber o link em instantes. Ele vale por 1 hora.
        </p>
      </div>

      <form
        v-else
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
          :error="emailErr || undefined"
        >
          <UInput
            v-model="email"
            type="email"
            class="w-full"
            placeholder="voce@clinica.com.br"
            icon="i-lucide-mail"
            autocomplete="email"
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
          Enviar link
        </UButton>
      </form>
    </UCard>

    <p class="text-center text-caption text-muted mt-4">
      <ULink
        to="/login"
        class="text-primary font-medium"
      >
        Voltar para o login
      </ULink>
    </p>
  </div>
</template>
