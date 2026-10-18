import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitest/config'
import { defineVitestProject } from '@nuxt/test-utils/config'

export default defineConfig({
  test: {
    projects: [
      {
        // Funções puras (utils, cliente da API): Node, sem subir o Nuxt.
        // É onde o teste de mutação é confiável (AGENTS.md §11).
        resolve: {
          alias: { '~': fileURLToPath(new URL('./app', import.meta.url)) }
        },
        test: {
          name: 'unit',
          include: ['tests/unit/**/*.test.ts'],
          environment: 'node'
        }
      },
      await defineVitestProject({
        // Composables e componentes que dependem do app Nuxt.
        test: {
          name: 'nuxt',
          include: ['tests/nuxt/**/*.test.ts'],
          environment: 'nuxt',
          // A primeira montagem carrega o app Nuxt inteiro (alguns segundos a
          // frio, mais com vários arquivos em paralelo), inclusive no beforeAll.
          testTimeout: 30_000,
          hookTimeout: 30_000
        }
      })
    ]
  }
})
