<script setup lang="ts">
/**
 * Botão "Exportar" do Financeiro: busca o CSV do filtro atual (`fetchCsv`) e o
 * baixa com BOM, para o Excel ler o UTF-8. Erro vira aviso.
 */
const props = defineProps<{
  fetchCsv: () => Promise<string>
  filename: string
  errorText: string
}>()

const toast = useToast()
const isExporting = ref(false)

async function exportCsv() {
  isExporting.value = true
  try {
    const csv = await props.fetchCsv()
    const url = URL.createObjectURL(new Blob([withCsvBom(csv)], { type: 'text/csv;charset=utf-8' }))
    const link = document.createElement('a')
    link.href = url
    link.download = props.filename
    link.click()
    URL.revokeObjectURL(url)
  } catch (err) {
    toast.add({ title: 'Erro', description: friendlyError(err, props.errorText), color: 'error' })
  } finally {
    isExporting.value = false
  }
}
</script>

<template>
  <UButton
    variant="outline"
    color="neutral"
    icon="i-lucide-download"
    :loading="isExporting"
    @click="exportCsv"
  >
    Exportar
  </UButton>
</template>
