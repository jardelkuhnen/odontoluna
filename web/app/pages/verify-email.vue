<script setup lang="ts">
definePageMeta({
  layout: 'guest',
  public: true
})

// O token vai na URL: não repassar a URL em Referer.
useSeoMeta({ title: 'Confirmar e-mail · OdontoLuna', referrer: 'no-referrer' })

const { verifyEmail, resendVerification } = useSignup()
const route = useRoute()

type State = 'verifying' | 'verified' | 'failed'
const state = ref<State>('verifying')
const failure = ref('')

// Reenvio de link quando o atual falhou.
const email = ref('')
const emailErr = ref('')
// Erro da API que não é do campo de e-mail.
const resendError = ref('')
const isResending = ref(false)
const resent = ref(false)

// O token é de uso único: confirma só no navegador, para o SSR não gastá-lo.
onMounted(async () => {
  const token = route.query.token
  if (typeof token !== 'string' || !token) {
    failure.value = 'Link inválido. Solicite um novo.'
    state.value = 'failed'
    return
  }
  try {
    await verifyEmail(token)
    state.value = 'verified'
  } catch (error: unknown) {
    failure.value = toApiError(error).message
    state.value = 'failed'
  }
})

async function onResend() {
  resendError.value = ''
  emailErr.value = emailError(email.value)
  if (emailErr.value) return
  isResending.value = true
  try {
    await resendVerification(email.value)
    resent.value = true
  } catch (error: unknown) {
    const { fields, message } = apiFormErrors(toApiError(error), ['email'])
    emailErr.value = fields.email ?? ''
    resendError.value = message
  } finally {
    isResending.value = false
  }
}

watch(email, () => {
  emailErr.value = ''
  resendError.value = ''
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
        Confirmar e-mail
      </h1>
    </div>

    <UCard>
      <div
        v-if="state === 'verifying'"
        class="flex items-center justify-center gap-2 py-6 text-muted"
        role="status"
      >
        <UIcon
          name="i-lucide-loader-circle"
          class="w-5 h-5 animate-spin motion-reduce:animate-none"
        />
        <span class="text-body">Confirmando seu e-mail…</span>
      </div>

      <div
        v-else-if="state === 'verified'"
        class="space-y-4 text-center"
      >
        <UIcon
          name="i-lucide-circle-check"
          class="w-10 h-10 mx-auto"
          :style="{ color: 'var(--color-success-accent)' }"
        />
        <p class="text-body text-default">
          E-mail confirmado. Agora você já pode entrar.
        </p>
        <UButton
          to="/login"
          color="primary"
          variant="soft"
          block
        >
          Entrar
        </UButton>
      </div>

      <div
        v-else
        class="space-y-4"
      >
        <div
          class="alert-surface-danger rounded-token-md px-3 py-2 flex items-start gap-2"
          role="alert"
        >
          <UIcon
            name="i-lucide-circle-alert"
            class="w-4 h-4 mt-0.5 shrink-0"
            :style="{ color: 'var(--color-danger-accent)' }"
          />
          <span class="text-body">
            {{ failure }}
          </span>
        </div>

        <p
          v-if="resent"
          class="text-body text-muted"
          role="status"
        >
          Se houver uma conta aguardando confirmação para
          <strong class="text-default">{{ email.trim() }}</strong>,
          enviamos um novo link.
        </p>

        <form
          v-else
          class="space-y-4"
          novalidate
          @submit.prevent="onResend"
        >
          <div
            v-if="resendError"
            class="alert-surface-danger rounded-token-md px-3 py-2 flex items-start gap-2"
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
          <p class="text-body text-muted">
            Informe seu e-mail para receber um novo link de confirmação.
          </p>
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
              :disabled="isResending"
            />
          </UFormField>
          <UButton
            type="submit"
            color="primary"
            variant="soft"
            block
            :loading="isResending"
            :disabled="isResending"
          >
            Reenviar link
          </UButton>
        </form>
      </div>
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
