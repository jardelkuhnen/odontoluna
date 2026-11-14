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

// Vista oclusal da arcada do dente: o centro da coroa cai na tela e o clique o seleciona.
async function selectOcclusal(page: Page, tooth: number) {
  await page.getByRole('tab', { name: tooth < 30 ? 'Superior' : 'Inferior', exact: true }).click()
  await page.waitForTimeout(800)
  const { x, y } = await toothPoint(page, tooth)
  await page.mouse.click(x, y)
  await expect(page.getByTestId('last-select')).toContainText(`Dente ${tooth}`)
}

test('abre a estrutura, move a profundidade e destaca uma camada, sem erro no console', async ({ page }) => {
  const errors = await openBench(page)
  const canvas = page.getByTestId('odontogram-3d-canvas')
  await selectOcclusal(page, 16)
  const arch = await canvas.screenshot()

  await page.getByTestId('structure-open').click()
  await expect(page.getByTestId('structure-title')).toHaveText('Estrutura do dente 16')
  await page.waitForTimeout(400)
  // Molar superior: corte mésio-distal; as abas da câmera dão lugar aos controles do corte.
  await expect(page.getByRole('tab', { name: 'Mésio-distal' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tab', { name: 'Perspectiva' })).toBeHidden()
  await expect(page.getByTestId('structure-open')).toBeHidden()
  await expect(page.getByTestId('tooth-layers').getByRole('button')).toHaveCount(7)
  const cut = await canvas.screenshot()
  expect(cut.length).toBeGreaterThan(20_000)
  expect(Buffer.compare(arch, cut)).not.toBe(0)

  const depth = page.getByRole('slider', { name: 'Profundidade' })
  await depth.press('Home')
  await expect(page.getByTestId('cut-output')).toHaveText('0%')
  await page.waitForTimeout(200)
  const whole = await canvas.screenshot()
  await depth.press('End')
  await expect(page.getByTestId('cut-output')).toHaveText('90%')
  await page.waitForTimeout(200)
  const deep = await canvas.screenshot()
  expect(Buffer.compare(whole, deep)).not.toBe(0)
  expect(Buffer.compare(cut, deep)).not.toBe(0)

  const pulp = page.getByTestId('layer-pulp')
  await pulp.click()
  await expect(pulp).toHaveAttribute('aria-pressed', 'true')
  await page.waitForTimeout(200)
  const focused = await canvas.screenshot()
  expect(Buffer.compare(deep, focused)).not.toBe(0)
  await page.getByTestId('layer-dentin').click()
  await expect(pulp).toHaveAttribute('aria-pressed', 'false')
  await expect(page.getByTestId('layer-dentin')).toHaveAttribute('aria-pressed', 'true')
  await page.getByTestId('layer-dentin').click()
  await expect(page.getByTestId('layer-dentin')).toHaveAttribute('aria-pressed', 'false')

  // Trocar o plano volta ao meio do dente.
  await page.getByRole('tab', { name: 'Vestíbulo-lingual' }).click()
  await expect(page.getByTestId('cut-output')).toHaveText('50%')
  await page.getByRole('switch', { name: 'Osso e gengiva' }).click()
  await page.getByRole('switch', { name: 'Osso e gengiva' }).click()
  await page.getByRole('button', { name: 'Voltar à vista inicial' }).click()
  await page.getByRole('button', { name: 'Aproximar' }).click()
  await page.getByRole('button', { name: 'Afastar' }).click()
  await page.waitForTimeout(300)

  await page.getByTestId('structure-back').click()
  await expect(page.getByTestId('structure-title')).toBeHidden()
  await expect(page.getByRole('tab', { name: 'Perspectiva' })).toBeVisible()
  await expect(page.getByTestId('structure-open')).toBeVisible()
  expect(errors).toEqual([])
})

test('Enter abre a estrutura do dente selecionado e Escape volta à arcada', async ({ page }) => {
  const errors = await openBench(page)
  await page.getByTestId('tooth-label-11').click()
  await page.getByTestId('odontogram-3d-canvas').focus()
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('structure-title')).toHaveText('Estrutura do dente 11')
  // Incisivo: corte vestíbulo-lingual.
  await expect(page.getByRole('tab', { name: 'Vestíbulo-lingual' })).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('structure-title')).toBeHidden()
  // Ainda selecionado: Escape dentro da estrutura não limpa a seleção.
  await expect(page.getByTestId('last-select')).toHaveText('Dente 11')
  expect(errors).toEqual([])
})

// Ausente e com implante não têm estrutura natural: o botão fica desligado e explica.
for (const { tooth, why } of [{ tooth: 24, why: 'ausente' }, { tooth: 36, why: 'com implante' }, { tooth: 46, why: 'com implante existente' }]) {
  test(`dente ${tooth} ${why} não abre a estrutura`, async ({ page }) => {
    await openBench(page)
    await selectOcclusal(page, tooth)
    await expect(page.getByTestId('structure-open')).toBeDisabled()
    await expect(page.getByTestId('structure-unavailable')).toBeVisible()
    await page.getByTestId('odontogram-3d-canvas').focus()
    await page.keyboard.press('Enter')
    await expect(page.getByTestId('structure-title')).toBeHidden()
  })
}

for (const mode of ['light', 'dark'] as const) {
  for (const [name, size] of [['desktop', { width: 1440, height: 900 }], ['celular', { width: 390, height: 844 }]] as const) {
    test(`capturas da estrutura: ${name}, ${mode}`, async ({ page }, testInfo) => {
      await page.setViewportSize(size)
      const errors = await openBench(page, mode)
      await page.getByTestId('tooth-label-11').click()
      await page.getByTestId('structure-open').click()
      await expect(page.getByTestId('structure-title')).toBeVisible()
      await page.waitForTimeout(500)
      await page.screenshot({ path: testInfo.outputPath(`estrutura-incisivo-${name}-${mode}.png`), fullPage: true })
      await page.getByTestId('structure-back').click()
      await selectOcclusal(page, 16)
      await page.getByTestId('structure-open').click()
      await expect(page.getByTestId('structure-title')).toBeVisible()
      await page.waitForTimeout(500)
      await page.screenshot({ path: testInfo.outputPath(`estrutura-molar-${name}-${mode}.png`), fullPage: true })
      await page.getByTestId('layer-pulp').click()
      await page.waitForTimeout(300)
      await page.screenshot({ path: testInfo.outputPath(`estrutura-polpa-${name}-${mode}.png`), fullPage: true })
      expect(errors).toEqual([])
    })
  }
}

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
