import { defineVitestConfig } from '@nuxt/test-utils/config'

export default defineVitestConfig({
  test: {
    environment: 'nuxt',
    // A primeira montagem carrega o app Nuxt inteiro (alguns segundos a frio).
    testTimeout: 30_000,
    // Specs do Playwright rodam no próprio runner (npm run e2e).
    exclude: ['**/node_modules/**', '**/.nuxt/**', '.stryker-tmp/**', 'tests/e2e/**']
  }
})
