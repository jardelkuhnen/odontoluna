<script setup lang="ts">
// PROTÓTIPO JBK-136. Tabela alternativa: sempre no DOM (leitor de tela lê), visível quando
// o usuário escolhe "Ver como tabela". Mesmo dado do gráfico, sem depender de cor.
interface Column {
  key: string
  label: string
  numeric?: boolean
}

interface Props {
  caption: string
  columns: Column[]
  rows: Record<string, string>[]
  visible: boolean
}

defineProps<Props>()
</script>

<template>
  <div :class="visible ? 'overflow-x-auto' : 'sr-only'">
    <table class="w-full text-body">
      <caption class="text-caption text-muted text-left pb-2">
        {{ caption }}
      </caption>
      <thead>
        <tr>
          <th
            v-for="col in columns"
            :key="col.key"
            scope="col"
            class="text-caption font-semibold text-muted py-2 pr-4 whitespace-nowrap"
            :class="col.numeric ? 'text-right' : 'text-left'"
          >
            {{ col.label }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="(row, i) in rows"
          :key="i"
          class="border-t border-subtle hover:bg-surface-muted"
        >
          <template
            v-for="(col, c) in columns"
            :key="col.key"
          >
            <th
              v-if="c === 0"
              scope="row"
              class="py-2.5 pr-4 text-left font-normal text-default whitespace-nowrap"
            >
              {{ row[col.key] }}
            </th>
            <td
              v-else
              class="py-2.5 pr-4 tnum whitespace-nowrap"
              :class="col.numeric ? 'text-right' : 'text-left'"
            >
              {{ row[col.key] }}
            </td>
          </template>
        </tr>
      </tbody>
    </table>
  </div>
</template>
