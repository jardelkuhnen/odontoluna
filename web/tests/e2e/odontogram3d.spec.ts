import { expect, test, type Page } from '@playwright/test'

// A vista 3D usa WebGL; em máquina sem GPU o Chromium só o abre com o SwiftShader (software) liberado.
test.use({ launchOptions: { args: ['--enable-unsafe-swiftshader'] } })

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

// Espera a câmera parar (a vista voa até o destino) e devolve o ponto do dente na página.
async function settledToothPoint(page: Page, tooth: number) {
  const read = () => page.evaluate(
    t => (window as unknown as { __odontogram3d: { screenOf: (n: number) => { x: number, y: number } | null } }).__odontogram3d.screenOf(t),
    tooth
  )
  let previous: { x: number, y: number } | null = null
  await expect.poll(async () => {
    const now = await read()
    const still = !!now && !!previous && Math.hypot(now.x - previous.x, now.y - previous.y) < 0.5
    previous = now
    return still
  }, { intervals: [100], timeout: 5_000 }).toBe(true)
  return toothPoint(page, tooth)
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
  // A cena muda com as vistas, o osso e a abertura: espera o palco redesenhar.
  await expect.poll(async () => Buffer.compare(first, await canvas.screenshot())).not.toBe(0)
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
    const { x, y } = await settledToothPoint(page, tooth)
    await page.mouse.click(x, y)
    await expect(page.getByTestId('last-select')).toHaveText(`Dente ${tooth}, face ${surface}`)
  })
}

// Na vista de frente o centro da coroa é a face vestibular.
for (const tooth of [11, 21, 31, 41]) {
  test(`tocar no incisivo ${tooth} na vista de frente seleciona a face buccal`, async ({ page }) => {
    await openBench(page)
    await page.getByRole('tab', { name: 'Frente', exact: true }).click()
    const { x, y } = await settledToothPoint(page, tooth)
    await page.mouse.click(x, y)
    await expect(page.getByTestId('last-select')).toHaveText(`Dente ${tooth}, face buccal`)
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
  const canvas = page.getByTestId('odontogram-3d-canvas')
  // O destaque sob o ponteiro roda num quadro de animação: dois quadros bastam para ele aparecer.
  await page.mouse.move(x, y)
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  await expect(canvas).toHaveCSS('cursor', 'grab')
  await page.mouse.click(x, y)
  await canvas.focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByTestId('last-select')).toHaveText('Nenhum dente selecionado')
})

test('fora da somente leitura, o ponteiro vira mão sobre um dente', async ({ page }) => {
  await openBench(page)
  const { x, y } = await toothPoint(page, 11)
  await page.mouse.move(x, y)
  await expect(page.getByTestId('odontogram-3d-canvas')).toHaveCSS('cursor', 'pointer')
})

// Simula o navegador tirando (e devolvendo) o contexto, como ao voltar do segundo plano.
async function loseContext(page: Page) {
  await page.getByTestId('odontogram-3d-canvas').evaluate((el) => {
    const canvas = el as HTMLCanvasElement
    const gl = (canvas.getContext('webgl2') ?? canvas.getContext('webgl')) as WebGLRenderingContext
    const ext = gl.getExtension('WEBGL_lose_context')!
    ext.loseContext()
    ;(window as unknown as { __restoreContext: () => void }).__restoreContext = () => ext.restoreContext()
  })
}

test('contexto WebGL perdido e restaurado: a vista volta a pintar', async ({ page }) => {
  const errors = await openBench(page)
  await loseContext(page)
  await page.evaluate(() => (window as unknown as { __restoreContext: () => void }).__restoreContext())
  const canvas = page.getByTestId('odontogram-3d-canvas')
  await expect.poll(async () => (await canvas.screenshot()).length, { timeout: 8_000 }).toBeGreaterThan(20_000)
  await expect(page.getByTestId('odontogram-3d-unsupported')).toBeHidden()
  expect(errors).toEqual([])
})

test('contexto WebGL perdido e não restaurado: mostra o aviso', async ({ page }) => {
  await openBench(page)
  await loseContext(page)
  await expect(page.getByTestId('odontogram-3d-unsupported')).toBeVisible({ timeout: 8_000 })
})

for (const mode of ['light', 'dark'] as const) {
  for (const [name, size] of [['desktop', { width: 1440, height: 900 }], ['celular', { width: 390, height: 844 }]] as const) {
    test(`capturas da bancada: ${name}, ${mode}`, async ({ page }, testInfo) => {
      await page.setViewportSize(size)
      const errors = await openBench(page, mode)
      await settledToothPoint(page, 11)
      await page.screenshot({ path: testInfo.outputPath(`odontogram3d-${name}-${mode}.png`), fullPage: true })
      expect(errors).toEqual([])
    })
  }
}
