<script setup lang="ts">
/**
 * Tabela alternativa do gráfico (WCAG): sempre no DOM, para o leitor de tela;
 * visível quando o usuário escolhe "Ver como tabela". Mesmo dado do gráfico,
 * sem depender de cor.
 */
import type { ChartTable } from '~/utils/charts'

interface Props {
  table: ChartTable
  visible: boolean
}

defineProps<Props>()
</script>

<template>
  <div :class="visible ? 'overflow-x-auto' : 'sr-only'">
    <table class="w-full text-body">
      <caption class="text-caption text-muted text-left pb-2">
        {{ table.caption }}
      </caption>
      <thead>
        <tr>
          <th
            v-for="col in table.columns"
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
          v-for="(row, i) in table.rows"
          :key="i"
          class="border-t border-subtle hover:bg-surface-muted"
        >
          <template
            v-for="(col, c) in table.columns"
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
