<script setup lang="ts">
/**
 * /settings/hours — horário de funcionamento da semana, com uma ou mais
 * faixas por dia. Dia sem faixa é dia fechado. A agenda sombreia o que fica
 * fora e avisa ao marcar nele, mas não bloqueia.
 */
import { ApiError } from '~/composables/useApi'

definePageMeta({ roles: ['admin'] })

useSeoMeta({ title: 'Horário de funcionamento · OdontoLuna' })

const clinicHours = useClinicHours()
const toast = useToast()

const { data: hours, error } = await useAsyncData('settings:hours', () => clinicHours.list())

const form = ref<HoursForm | null>(null)
watch(hours, (h) => {
  if (h) form.value = hoursToForm(h)
}, { immediate: true })

const fieldErrors = ref<Record<string, string>>({})
const formError = ref<string | null>(null)
const isSubmitting = ref(false)

function addRange(weekday: number) {
  const ranges = form.value![weekday]!
  ranges.push(newRange(ranges))
}

function removeRange(weekday: number, index: number) {
  form.value![weekday]!.splice(index, 1)
  fieldErrors.value = {}
}

async function save() {
  if (!form.value) return
  fieldErrors.value = hoursFormErrors(form.value)
  formError.value = null
  if (Object.keys(fieldErrors.value).length) return
  isSubmitting.value = true
  try {
    hours.value = await clinicHours.replace(formToHours(form.value))
    toast.add({ title: 'Horário de funcionamento salvo', color: 'success' })
  } catch (err) {
    if (!(err instanceof ApiError)) {
      toast.add({ title: 'Erro', description: 'Não foi possível salvar o horário.', color: 'error' })
      throw err
    }
    fieldErrors.value = apiHoursErrors(form.value, err.fields)
    if (!Object.keys(fieldErrors.value).length) formError.value = err.message
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <div class="max-w-3xl">
    <DetailPageHeader
      title="Horário de funcionamento"
      subtitle="A agenda sombreia o que fica fora do horário e avisa ao marcar nele."
      :back-to="{ to: '/settings', label: 'Configurações' }"
      class="mb-6"
    />

    <UAlert
      v-if="error"
      color="error"
      variant="soft"
      icon="i-lucide-alert-circle"
      description="Não foi possível carregar o horário de funcionamento."
    />

    <form
      v-else-if="form"
      class="space-y-[var(--density-gap,1rem)]"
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

      <SectionCard
        icon="i-lucide-clock"
        title="Semana"
      >
        <ul class="divide-y divide-[var(--color-border-subtle)]">
          <li
            v-for="day in WEEK_DAYS"
            :key="day.weekday"
            class="flex flex-col sm:flex-row sm:items-start gap-2 sm:gap-4 py-3 first:pt-0 last:pb-0"
            :data-testid="`hours-day-${day.weekday}`"
          >
            <span class="sm:w-36 sm:pt-1.5 text-ui text-default shrink-0">{{ day.label }}</span>
            <div class="flex-1 space-y-2">
              <div
                v-for="(range, i) in form[day.weekday]"
                :key="i"
                class="flex items-start gap-2"
              >
                <UFormField
                  :error="fieldErrors[rangeKey(day.weekday, i, 'opens_at')]"
                  :name="rangeKey(day.weekday, i, 'opens_at')"
                >
                  <UInput
                    v-model="range.opens_at"
                    type="time"
                    class="w-36 tnum"
                    :aria-label="`${day.label}: abre às`"
                  />
                </UFormField>
                <span
                  class="pt-1.5 text-subtle"
                  aria-hidden="true"
                >–</span>
                <UFormField
                  :error="fieldErrors[rangeKey(day.weekday, i, 'closes_at')]"
                  :name="rangeKey(day.weekday, i, 'closes_at')"
                >
                  <UInput
                    v-model="range.closes_at"
                    type="time"
                    class="w-36 tnum"
                    :aria-label="`${day.label}: fecha às`"
                  />
                </UFormField>
                <UButton
                  icon="i-lucide-x"
                  size="xs"
                  variant="ghost"
                  color="neutral"
                  class="mt-1"
                  :aria-label="`Remover faixa de ${day.label}`"
                  @click="removeRange(day.weekday, i)"
                />
              </div>
              <div class="flex items-center gap-3">
                <span
                  v-if="!form[day.weekday]!.length"
                  class="text-body text-subtle"
                >Fechado</span>
                <UButton
                  size="xs"
                  variant="ghost"
                  color="neutral"
                  icon="i-lucide-plus"
                  @click="addRange(day.weekday)"
                >
                  Adicionar faixa
                </UButton>
              </div>
            </div>
          </li>
        </ul>
      </SectionCard>

      <div class="flex justify-end">
        <UButton
          type="submit"
          color="primary"
          :loading="isSubmitting"
        >
          Salvar horário
        </UButton>
      </div>
    </form>
  </div>
</template>
