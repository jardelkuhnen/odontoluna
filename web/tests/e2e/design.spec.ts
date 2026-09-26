import { expect, test, type Page } from '@playwright/test'

// Cliques antes da hidratação não chegam aos handlers do Vue.
async function gotoHydrated(page: Page, url: string) {
  await page.goto(url)
  await page.waitForFunction(() => {
    const w = window as unknown as { useNuxtApp?: () => { isHydrating?: boolean } }
    return w.useNuxtApp?.().isHydrating === false
  })
}

// Vitrine do design system (/_design) nos modos claro e escuro. As capturas
// ficam em test-results/ para comparar com as telas do DentalPin.
for (const mode of ['light', 'dark'] as const) {
  test(`vitrine do design system no modo ${mode}`, async ({ page }, testInfo) => {
    await page.addInitScript((m) => {
      localStorage.setItem('nuxt-color-mode', m)
    }, mode)
    await gotoHydrated(page, '/_design')

    await expect(page.getByRole('heading', { level: 1, name: 'Design system' })).toBeVisible()
    await expect(page.locator('html')).toHaveClass(new RegExp(`\\b${mode}\\b`))

    for (const name of [
      'StatusBadge', 'Money', 'SegmentedControl e DensityToggle', 'SearchBar e FilterBar',
      'SectionCard', 'Detalhes', 'ListRow e PaginationBar', 'DetailPageHeader', 'DataListLayout'
    ]) {
      await expect(page.getByRole('heading', { name, exact: true })).toBeVisible()
    }
    await expect(page.getByText('R$ 1.500,00').first()).toBeVisible()
    await expect(page.getByText('Página 2 de 5')).toBeVisible()

    await page.screenshot({ path: testInfo.outputPath(`design-${mode}.png`), fullPage: true })
  })
}

test('densidade compacta pelo botão do cabeçalho', async ({ page }) => {
  await gotoHydrated(page, '/_design')
  const html = page.locator('html')
  await expect(html).toHaveClass(/density-comfortable/)
  await page.getByRole('banner').getByRole('button', { name: 'Visão compacta' }).click()
  await expect(html).toHaveClass(/density-compact/)
})
