import { expect, test, type Page } from '@playwright/test'

// JBK-168: remover item do orçamento em rascunho pede confirmação (API de
// verdade, com o seed de demonstração). Nada é gravado: remover só mexe no
// formulário até "Salvar", e cada teste abre a página de novo.
//
//   E2E_REAL_API=1 E2E_BASE_URL=http://localhost:3000 TEST_PASSWORD=... npm run e2e -- orcamento-remover-item
const realApi = !!process.env.E2E_REAL_API
const password = process.env.TEST_PASSWORD ?? ''

test.skip(!realApi || !password, 'Precisa de E2E_REAL_API=1 e TEST_PASSWORD (API de verdade com o seed de demonstração).')

async function login(page: Page) {
  await page.goto('/login')
  await page.waitForLoadState('networkidle')
  await page.getByLabel('E-mail').fill('admin@demo.odontoluna.dev')
  await page.getByLabel('Senha').fill(password)
  await page.getByRole('button', { name: 'Entrar' }).click()
  await expect(page).not.toHaveURL(/\/login/)
}

/** O SSR já mostra os botões; clicar antes da hidratação não faz nada. */
async function hydrated(page: Page) {
  await page.waitForFunction(() => {
    const w = window as unknown as { useNuxtApp?: () => { isHydrating?: boolean } }
    return w.useNuxtApp?.().isHydrating === false
  })
}

/** Abre um rascunho editável (sem plano) que tenha itens. */
async function openEditableDraft(page: Page) {
  await page.goto('/quotes?status=draft')
  const links = page.locator('a[href^="/quotes/"]')
  await expect(links.first()).toBeVisible()
  const hrefs = await links.evaluateAll(els => els.map(e => e.getAttribute('href')!))
  for (const href of hrefs) {
    await page.goto(href)
    // Sem "networkidle": o dev server mantém conexões abertas nesta página.
    await expect(page.getByTestId('print-quote')).toBeVisible()
    await hydrated(page)
    if (await page.getByRole('button', { name: 'Remover item' }).count()) return
  }
  throw new Error('O seed não trouxe rascunho editável com itens.')
}

const removeButtons = (page: Page) => page.getByRole('button', { name: 'Remover item' })
const modal = (page: Page) => page.getByTestId('remove-item-confirm')

test.beforeEach(async ({ page }) => {
  await login(page)
  await openEditableDraft(page)
})

test('remover item pede confirmação e não apaga antes de confirmar', async ({ page }) => {
  const items = page.getByTestId('quote-items').locator('li')
  const count = await items.count()
  const first = (await items.first().innerText()).split('\n')[0]!

  await removeButtons(page).first().click()
  await expect(modal(page)).toBeVisible()
  await expect(modal(page)).toContainText(first.split(' · ')[0]!)
  await expect(items).toHaveCount(count)
  await expect(page.getByTestId('unsaved-changes')).toHaveCount(0)
})

test('Cancelar mantém itens, ordem e total intactos', async ({ page }) => {
  const list = page.getByTestId('quote-items')
  const before = (await list.textContent()) ?? ''
  const total = await page.getByTestId('quote-total').innerText()

  await removeButtons(page).first().click()
  await modal(page).getByTestId('remove-item-cancel').click()

  await expect(modal(page)).toBeHidden()
  await expect(list).toHaveText(before)
  await expect(page.getByTestId('quote-total')).toHaveText(total)
  await expect(page.getByTestId('unsaved-changes')).toHaveCount(0)
})

test('confirmar tira o item e marca alterações não salvas', async ({ page }) => {
  const items = page.getByTestId('quote-items').locator('li')
  const count = await items.count()

  await removeButtons(page).first().click()
  await modal(page).getByTestId('remove-item-confirm-button').click()

  await expect(modal(page)).toBeHidden()
  await expect(items).toHaveCount(count - 1)
  await expect(page.getByTestId('unsaved-changes')).toBeVisible()
})
