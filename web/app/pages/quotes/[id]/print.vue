<script setup lang="ts">
/**
 * /quotes/[id]/print — orçamento para imprimir em A4, sem menu. A barra de
 * ações some na impressão (`print:hidden`). Valores são da API.
 */
import { ApiError } from '~/composables/useApi'

definePageMeta({ layout: 'print' })

const route = useRoute()
const quotesApi = useQuotes()
const clinicApi = useClinic()

const quoteId = computed(() => String(route.params.id))

// 404 (inclusive de outra clínica) vira null: a página mostra "não encontrado".
const { data: quote, error } = await useAsyncData(
  () => `quote-print:${quoteId.value}`,
  async () => {
    try {
      return await quotesApi.get(quoteId.value)
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) return null
      throw err
    }
  }
)
const { data: clinic } = await useAsyncData('quote-print:clinic', () => clinicApi.get())

const notFound = computed(() => quote.value === null && !error.value)
const addressLines = computed(() => clinic.value ? clinicAddressLines(clinic.value) : [])
const contactLine = computed(() =>
  [formatPhone(clinic.value?.phone), clinic.value?.email].filter(Boolean).join(' · ')
)

function printPage() {
  window.print()
}

useSeoMeta({
  title: () => quote.value ? `Orçamento ${formatQuoteNumber(quote.value.number)} · OdontoLuna` : 'Orçamento · OdontoLuna'
})
</script>

<template>
  <main class="mx-auto max-w-[210mm] p-6 print:max-w-none print:p-0">
    <div
      v-if="!quote"
      class="py-16 text-center text-body text-muted"
    >
      {{ notFound ? 'Orçamento não encontrado.' : 'Não foi possível carregar o orçamento.' }}
    </div>

    <template v-else>
      <div class="mb-4 flex items-center justify-between print:hidden">
        <UButton
          color="neutral"
          variant="ghost"
          icon="i-lucide-arrow-left"
          :to="`/quotes/${quote.id}`"
        >
          Voltar
        </UButton>
        <UButton
          icon="i-lucide-printer"
          data-testid="print-now"
          @click="printPage"
        >
          Imprimir
        </UButton>
      </div>

      <article
        class="space-y-6 bg-white p-8 text-black shadow-sm print:p-0 print:shadow-none"
        data-testid="quote-print"
      >
        <header class="flex items-start justify-between gap-6 border-b border-black/20 pb-4">
          <div class="space-y-0.5 text-sm">
            <h1 class="text-xl font-semibold">
              {{ clinic?.trade_name }}
            </h1>
            <p v-if="clinic?.legal_name && clinic.legal_name !== clinic.trade_name">
              {{ clinic.legal_name }}
            </p>
            <p v-if="clinic">
              {{ DOCUMENT_TYPE_LABEL[clinic.document_type] }} {{ formatDocument(clinic.document_type, clinic.document) }}
            </p>
            <p v-if="clinic?.cro_responsible">
              CRO {{ clinic.cro_responsible }}
            </p>
            <p
              v-for="line in addressLines"
              :key="line"
            >
              {{ line }}
            </p>
            <p v-if="contactLine">
              {{ contactLine }}
            </p>
          </div>
          <div class="text-right text-sm">
            <p class="text-lg font-semibold">
              Orçamento {{ formatQuoteNumber(quote.number) }}
            </p>
            <p>Emitido em {{ formatDate(quote.created_at) }}</p>
            <p v-if="quote.valid_until">
              Válido até {{ formatDate(quote.valid_until) }}
            </p>
          </div>
        </header>

        <section class="grid grid-cols-2 gap-4 text-sm">
          <div>
            <p class="text-xs uppercase text-black/60">
              Paciente
            </p>
            <p class="font-medium">
              {{ quote.patient_name }}
            </p>
          </div>
          <div>
            <p class="text-xs uppercase text-black/60">
              Dentista
            </p>
            <p class="font-medium">
              {{ quote.dentist_name ?? '—' }}
            </p>
          </div>
        </section>

        <table class="w-full border-collapse text-sm">
          <thead>
            <tr class="border-b border-black/40 text-left">
              <th class="py-1.5 pr-2 font-medium">
                Procedimento
              </th>
              <th class="w-16 py-1.5 pr-2 font-medium">
                Dente
              </th>
              <th class="w-12 py-1.5 pr-2 text-right font-medium">
                Qtd.
              </th>
              <th class="w-28 py-1.5 pr-2 text-right font-medium">
                Unitário
              </th>
              <th class="w-28 py-1.5 text-right font-medium">
                Total
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="it in quote.items ?? []"
              :key="it.id"
              class="break-inside-avoid border-b border-black/10 align-top"
            >
              <td class="py-1.5 pr-2">
                {{ it.description }}
                <span
                  v-if="it.discount_cents"
                  class="block text-xs text-black/60"
                >
                  Desconto: {{ formatMoney(it.discount_cents) }}
                </span>
              </td>
              <td class="py-1.5 pr-2 tabular-nums">
                {{ it.tooth ?? '' }}
              </td>
              <template v-if="it.informational">
                <td
                  class="py-1.5 pr-2 text-right"
                  colspan="3"
                  data-testid="informational-line"
                >
                  <em>Informativo · não entra no total</em>
                </td>
              </template>
              <template v-else>
                <td class="py-1.5 pr-2 text-right tabular-nums">
                  {{ it.quantity }}
                </td>
                <td class="py-1.5 pr-2 text-right tabular-nums">
                  {{ formatMoney(it.unit_price_cents) }}
                </td>
                <td class="py-1.5 text-right tabular-nums">
                  {{ formatMoney(it.total_cents) }}
                </td>
              </template>
            </tr>
          </tbody>
        </table>

        <dl class="ml-auto w-64 space-y-1 text-sm tabular-nums">
          <div class="flex justify-between">
            <dt>Subtotal</dt>
            <dd>{{ formatMoney(quote.subtotal_cents) }}</dd>
          </div>
          <div
            v-if="quote.discount_cents"
            class="flex justify-between"
          >
            <dt>Desconto</dt>
            <dd>− {{ formatMoney(quote.discount_cents) }}</dd>
          </div>
          <div class="flex justify-between border-t border-black/40 pt-1 text-base font-semibold">
            <dt>Total</dt>
            <dd>{{ formatMoney(quote.total_cents) }}</dd>
          </div>
        </dl>

        <section
          v-if="quote.notes"
          class="break-inside-avoid text-sm"
        >
          <p class="text-xs uppercase text-black/60">
            Observações
          </p>
          <p class="whitespace-pre-line">
            {{ quote.notes }}
          </p>
        </section>

        <footer class="grid grid-cols-2 gap-12 break-inside-avoid pt-16 text-center text-sm">
          <div class="border-t border-black pt-1">
            {{ quote.dentist_name ?? 'Dentista' }}
          </div>
          <div class="border-t border-black pt-1">
            {{ quote.patient_name }}
          </div>
        </footer>
      </article>
    </template>
  </main>
</template>
