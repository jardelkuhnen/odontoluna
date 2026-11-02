<script setup lang="ts">
/**
 * Tela cheia de assinatura do termo de atendimento, aberta sempre que a
 * consulta é concluída: o termo em cima (clínica, paciente, dentista, data e
 * horário, procedimentos executados e as orientações ao paciente, que a
 * equipe preenche aqui), a caixa "li e concordo" (obrigatória para assinar), o
 * campo de assinatura com o dedo e os botões Limpar, Confirmar assinatura e
 * Concluir sem assinatura (sem exigir motivo).
 * Quem usa a tela conclui a consulta no `finish`; erro da API volta como `error`.
 *
 * A tela fica no `body`, fora do modal da consulta que a abriu. Esse modal
 * desliga `pointer-events` no body (por isso `pointer-events-auto` aqui) e
 * trata clique e foco fora dele como pedido para fechar, levando a tela
 * junto; então `pointerdown` e `focusin` não sobem daqui até o documento.
 */
import type { Appointment, PerformedProcedure, VisitSignature } from '~/types/api'

const props = defineProps<{
  appointment: Appointment
  clinicName: string
  procedures: PerformedProcedure[]
  saving: boolean
  error: string | null
}>()

const emit = defineEmits<{
  finish: [signature: VisitSignature | null]
  back: []
}>()

const GUIDANCE_MAX = 2000
/** Texto do aceite; a API guarda o mesmo texto na auditoria (signatures.ConsentText). */
const CONSENT_TEXT = 'Li e concordo com o termo de atendimento.'

const pad = ref<{ clear: () => void, toPng: () => string | null } | null>(null)
const empty = ref(true)
const guidance = ref('')
const consent = ref(false)

const guidanceError = computed(() =>
  guidance.value.length > GUIDANCE_MAX ? `No máximo ${GUIDANCE_MAX} caracteres` : null
)
const when = computed(() =>
  `${formatDateTime(props.appointment.starts_at)} às ${formatDateTime(props.appointment.ends_at).split(' ').pop()}`
)

function confirm() {
  const png = pad.value?.toPng()
  if (!png || guidanceError.value || !consent.value) return
  emit('finish', { guidance: guidance.value.trim(), image: dataUrlToBase64(png), consent: true })
}
</script>

<template>
  <Teleport to="body">
    <div
      class="pointer-events-auto fixed inset-0 z-[100] overflow-y-auto bg-default"
      role="dialog"
      aria-modal="true"
      aria-labelledby="signature-title"
      data-testid="signature-screen"
      @pointerdown.stop
      @focusin.stop
    >
      <div class="mx-auto flex min-h-full w-full max-w-3xl flex-col gap-5 px-4 py-6 sm:px-8">
        <header class="flex items-start justify-between gap-3">
          <div>
            <h1
              id="signature-title"
              class="text-h1 text-default"
            >
              Termo de atendimento
            </h1>
            <p class="text-body text-muted">
              Confira o atendimento e assine com o dedo.
            </p>
          </div>
          <UButton
            variant="ghost"
            color="neutral"
            size="sm"
            icon="i-lucide-arrow-left"
            :disabled="saving"
            data-testid="signature-back"
            @click="emit('back')"
          >
            Voltar
          </UButton>
        </header>

        <UAlert
          v-if="error"
          color="error"
          variant="soft"
          icon="i-lucide-alert-circle"
          :description="error"
          data-testid="signature-error"
        />

        <section
          class="space-y-3"
          data-testid="signature-term"
        >
          <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-body">
            <dt class="text-muted">
              Clínica
            </dt>
            <dd class="text-default">
              {{ clinicName }}
            </dd>
            <dt class="text-muted">
              Paciente
            </dt>
            <dd class="text-default">
              {{ appointment.patient_name }}
            </dd>
            <dt class="text-muted">
              Dentista
            </dt>
            <dd class="text-default">
              {{ appointment.dentist_name }}
            </dd>
            <dt class="text-muted">
              Data e horário
            </dt>
            <dd class="text-default tabular-nums">
              {{ when }}
            </dd>
          </dl>

          <div>
            <h2 class="text-ui text-default">
              Procedimentos executados
            </h2>
            <p
              v-if="!procedures.length"
              class="text-body text-muted"
            >
              Nenhum procedimento registrado.
            </p>
            <ul
              v-else
              class="list-disc pl-5 text-body text-default"
              data-testid="signature-procedures"
            >
              <li
                v-for="p in procedures"
                :key="p.id"
              >
                {{ p.procedure_name }} <span class="text-muted tabular-nums">× {{ p.quantity }}</span>
              </li>
            </ul>
          </div>

          <UFormField
            label="Orientações ao paciente"
            :error="guidanceError ?? undefined"
            :hint="`${guidance.length}/${GUIDANCE_MAX}`"
          >
            <UTextarea
              v-model="guidance"
              :rows="3"
              class="w-full"
              placeholder="O que foi explicado ao paciente (cuidados, retorno, medicação)"
              data-testid="signature-guidance"
            />
          </UFormField>

          <p class="text-caption text-muted">
            Declaro que recebi o atendimento descrito acima e as orientações registradas neste termo.
          </p>

          <UCheckbox
            v-model="consent"
            :label="CONSENT_TEXT"
            :disabled="saving"
            data-testid="signature-consent"
          />
        </section>

        <section class="space-y-2">
          <h2 class="text-ui text-default">
            Assinatura do paciente ou responsável
          </h2>
          <SignaturePad
            ref="pad"
            @update:empty="empty = $event"
          />
        </section>

        <footer class="flex flex-wrap items-center justify-between gap-3 pb-4">
          <UButton
            variant="outline"
            color="neutral"
            icon="i-lucide-eraser"
            :disabled="empty || saving"
            data-testid="signature-clear"
            @click="pad?.clear()"
          >
            Limpar
          </UButton>
          <div class="flex flex-wrap gap-3">
            <UButton
              variant="outline"
              color="neutral"
              :disabled="saving"
              data-testid="signature-skip"
              @click="emit('finish', null)"
            >
              Concluir sem assinatura
            </UButton>
            <UButton
              color="primary"
              icon="i-lucide-pen-line"
              :loading="saving"
              :disabled="empty || !!guidanceError || !consent"
              data-testid="signature-confirm"
              @click="confirm"
            >
              Confirmar assinatura
            </UButton>
          </div>
        </footer>
      </div>
    </div>
  </Teleport>
</template>
