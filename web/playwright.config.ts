import { defineConfig, devices } from '@playwright/test'

/**
 * Fluxos no navegador contra o `nuxt dev` (npm run e2e), numa porta própria
 * para não colidir com o dev da porta 3000. Com E2E_BASE_URL, usa um
 * servidor já no ar e não sobe outro.
 */
const port = 3100
const baseURL = process.env.E2E_BASE_URL || `http://localhost:${port}`

export default defineConfig({
  testDir: './tests/e2e',
  timeout: 60_000,
  expect: { timeout: 5_000 },
  fullyParallel: false,
  retries: 0,
  workers: 1,
  reporter: [['list']],

  use: {
    baseURL,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    actionTimeout: 8_000,
    navigationTimeout: 30_000
  },

  webServer: process.env.E2E_BASE_URL
    ? undefined
    : {
        command: `npx nuxt dev --port ${port}`,
        // `/` só existe a partir da T-09; a vitrine responde 200 em dev.
        url: `${baseURL}/_design`,
        reuseExistingServer: !process.env.CI,
        timeout: 120_000
      },

  projects: [
    {
      name: 'chromium',
      use: {
        ...devices['Desktop Chrome'],
        // A vista 3D usa WebGL; em máquina sem GPU o Chromium cai no SwiftShader (software).
        launchOptions: { args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] }
      }
    }
  ]
})
