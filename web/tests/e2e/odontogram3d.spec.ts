import { expect, test, type Page } from '@playwright/test'

// Cliques antes da hidratação não chegam aos handlers do Vue.
async function gotoHydrated(page: Page, url: string) {
  await page.goto(url)
  await page.waitForFunction(() => {
    const w = window as unknown as { useNuxtApp?: () => { isHydrating?: boolean } }
    return w.useNuxtApp?.().isHydrating === false
  })
}

async function openBench(page: Page, mode: 'light' | 'dark' = 'light') {
  const errors: string[] = []
  page.on('console', (m) => {
    if (m.type() === 'error') errors.push(m.text())
  })
  page.on('pageerror', e => errors.push(String(e)))
  await page.addInitScript((m) => {
    localStorage.setItem('nuxt-color-mode', m)
  }, mode)
  await gotoHydrated(page, '/_odontogram3d')
  // O osso é gerado depois da primeira imagem.
  await expect(page.getByText('Gerando o crânio…')).toBeHidden({ timeout: 20_000 })
  return errors
}

async function toothPoint(page: Page, tooth: number) {
  const p = await page.evaluate(
    t => (window as unknown as { __odontogram3d: { screenOf: (n: number) => { x: number, y: number } | null } }).__odontogram3d.screenOf(t),
    tooth
  )
  expect(p, `dente ${tooth} visível`).not.toBeNull()
  const box = (await page.getByTestId('odontogram-3d-canvas').boundingBox())!
  return { x: box.x + p!.x, y: box.y + p!.y }
}

test('o palco pinta e o osso, a abertura e as vistas não geram erro', async ({ page }) => {
  const errors = await openBench(page)
  const canvas = page.getByTestId('odontogram-3d-canvas')
  const first = await canvas.screenshot()
  // Uma cena desenhada comprime pouco; um palco vazio vira um PNG minúsculo.
  expect(first.length).toBeGreaterThan(20_000)

  for (const name of ['Frente', 'Direita', 'Esquerda', 'Superior', 'Inferior', 'Crânio', 'Perspectiva']) {
    await page.getByRole('tab', { name, exact: true }).click()
  }
  for (const name of ['Sólido', 'Oculto', 'Raio-X']) {
    await page.getByRole('tab', { name, exact: true }).click()
  }
  await page.getByRole('slider', { name: 'Abertura da boca' }).press('End')
  await expect(page.getByTestId('jaw-output')).toHaveText('26°')
  await page.getByRole('switch', { name: 'Números' }).click()
  await page.getByRole('switch', { name: 'Números' }).click()
  await page.waitForTimeout(300)

  expect(Buffer.compare(first, await canvas.screenshot())).not.toBe(0)
  expect(errors).toEqual([])
})

// Na vista superior (de cima) o centro da coroa cai na face oclusal dos
// posteriores e na lingual dos anteriores, como `faceAt` prevê.
const UPPER = [
  { tooth: 11, kind: 'incisivo', surface: 'lingual' },
  { tooth: 13, kind: 'canino', surface: 'lingual' },
  { tooth: 15, kind: 'pré-molar', surface: 'occlusal' },
  { tooth: 16, kind: 'molar', surface: 'occlusal' }
]
for (const { tooth, kind, surface } of UPPER) {
  test(`tocar no ${kind} ${tooth} seleciona o dente e a face ${surface}`, async ({ page }) => {
    await openBench(page)
    await page.getByRole('tab', { name: 'Superior', exact: true }).click()
    await page.waitForTimeout(400)
    const { x, y } = await toothPoint(page, tooth)
    await page.mouse.click(x, y)
    await expect(page.getByTestId('last-select')).toHaveText(`Dente ${tooth}, face ${surface}`)
  })
}

test('os números são botões que selecionam o dente', async ({ page }) => {
  await openBench(page)
  await page.getByTestId('tooth-label-11').click()
  await expect(page.getByTestId('last-select')).toHaveText('Dente 11')
  await page.getByTestId('odontogram-3d-canvas').focus()
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('last-select')).toHaveText('Nenhum dente selecionado')
})

test('as setas percorrem os dentes na ordem da ficha', async ({ page }) => {
  await openBench(page)
  await page.getByTestId('odontogram-3d-canvas').focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByTestId('last-select')).toHaveText('Dente 21')
  await page.keyboard.press('ArrowRight')
  await expect(page.getByTestId('last-select')).toHaveText('Dente 22')
  await page.keyboard.press('ArrowDown')
  await expect(page.getByTestId('last-select')).toHaveText('Dente 32')
})

test('somente leitura não seleciona', async ({ page }) => {
  await openBench(page)
  await page.getByRole('switch', { name: 'Somente leitura' }).click()
  const { x, y } = await toothPoint(page, 11)
  await page.mouse.click(x, y)
  await page.getByTestId('odontogram-3d-canvas').focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByTestId('last-select')).toHaveText('Nenhum dente selecionado')
})

for (const mode of ['light', 'dark'] as const) {
  for (const [name, size] of [['desktop', { width: 1440, height: 900 }], ['celular', { width: 390, height: 844 }]] as const) {
    test(`capturas da bancada: ${name}, ${mode}`, async ({ page }, testInfo) => {
      await page.setViewportSize(size)
      const errors = await openBench(page, mode)
      await page.waitForTimeout(300)
      await page.screenshot({ path: testInfo.outputPath(`odontogram3d-${name}-${mode}.png`), fullPage: true })
      expect(errors).toEqual([])
    })
  }
}
