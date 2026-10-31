<script setup lang="ts">
definePageMeta({
  layout: 'guest',
  public: true
})

// O token vai na URL: não repassar a URL em Referer.
useSeoMeta({ title: 'Nova senha · OdontoLuna', referrer: 'no-referrer' })

const { resetPassword } = useSignup()
const route = useRoute()

const token = computed(() => typeof route.query.token === 'string' ? route.query.token : '')

const form = reactive({ password: '', passwordConfirm: '' })
const errors = ref<FieldErrors>({})
// Sem token, ou token recusado pela API: só resta pedir outro link.
const failure = ref(token.value ? '' : 'Link inválido. Solicite um novo.')
const isLoading = ref(false)
const done = ref(false)

async function onSubmit() {
  errors.value = passwordErrors(form.password, form.passwordConfirm)
  if (Object.keys(errors.value).length) return
  isLoading.value = true
  try {
    await resetPassword(token.value, form.password)
    done.value = true
  } catch (error: unknown) {
    // Sem erro na senha (token recusado, campo que a tela não tem), só
    // resta pedir outro link.
    const { fields, message } = apiFormErrors(toApiError(error), ['password'])
    errors.value = fields
    failure.value = message
  } finally {
    isLoading.value = false
  }
}

watch(() => form.password, () => {
  errors.value = { ...errors.value, password: '' }
})
watch(() => form.passwordConfirm, () => {
  errors.value = { ...errors.value, password_confirm: '' }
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
        Nova senha
      </h1>
    </div>

    <UCard>
      <div
        v-if="done"
        class="space-y-4 text-center"
      >
        <UIcon
          name="i-lucide-circle-check"
          class="w-10 h-10 mx-auto"
          :style="{ color: 'var(--color-success-accent)' }"
        />
        <p class="text-body text-default">
          Senha alterada. Entre com a senha nova.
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
        v-else-if="failure"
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
        <UButton
          to="/forgot-password"
          color="primary"
          variant="soft"
          block
        >
          Solicitar novo link
        </UButton>
      </div>

      <form
        v-else
        class="space-y-4"
        novalidate
        @submit.prevent="onSubmit"
      >
        <UFormField
          label="Senha nova"
          name="password"
          help="Mínimo de 8 caracteres"
          :error="errors.password || undefined"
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
          Salvar senha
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
