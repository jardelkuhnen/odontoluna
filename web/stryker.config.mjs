// @ts-check
// Teste de mutação (AGENTS.md §11, docs/adr/0002-testes-de-mutacao.md).
/** @type {import('@stryker-mutator/api/core').PartialStrykerOptions} */
export default {
  testRunner: 'vitest',
  plugins: ['@stryker-mutator/vitest-runner'],
  // O sandbox não copia o .nuxt/ (ignorado pelo git); gera de novo lá dentro.
  buildCommand: 'npx nuxt prepare',
  // Os testes importam pelo alias `~` do Nuxt, que o `related` não resolve.
  vitest: { related: false },
  // Por teste, o Stryker às vezes não atribui os testes do ambiente `nuxt`
  // ao mutante (falso "sem cobertura"); rodar todos custa o mesmo tempo aqui.
  coverageAnalysis: 'all',
  mutate: [
    'app/utils/**/*.ts',
    // Código de GPU e DOM (WebGL): coberto pelo E2E, fora da mutação (plano O3D, D2).
    '!app/utils/odontogram3d/gl/**',
    'app/composables/**/*.ts'
  ],
  incremental: true,
  incrementalFile: 'reports/stryker-incremental.json',
  reporters: ['clear-text', 'progress'],
  thresholds: { high: 90, low: 80, break: 80 }
}
