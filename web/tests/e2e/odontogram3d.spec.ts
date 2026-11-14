import { expect, test, type Locator, type Page } from '@playwright/test'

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

async function openBench(page: Page, mode: 'light' | 'dark' = 'light', query = '') {
  const errors: string[] = []
  page.on('console', (m) => {
    if (m.type() === 'error') errors.push(m.text())
  })
  page.on('pageerror', e => errors.push(String(e)))
  await page.addInitScript((m) => {
    localStorage.setItem('nuxt-color-mode', m)
  }, mode)
  await gotoHydrated(page, `/_odontogram3d${query}`)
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

// Espera o palco parar de mudar (a câmera voa até o destino).
async function settledCanvas(canvas: Locator) {
  let previous: Buffer | null = null
  await expect.poll(async () => {
    const now = await canvas.screenshot()
    const still = !!previous && Buffer.compare(previous, now) === 0
    previous = now
    return still
  }, { intervals: [150], timeout: 5_000 }).toBe(true)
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

// O centro da coroa é a face vestibular na vista que a mostra de frente, em qualquer tipo de dente:
// a de frente para os incisivos e a lateral para pré-molares e molares (de frente, o canino esconde
// o pré-molar e o pré-molar esconde o molar).
const BUCCAL = [
  { tooth: 11, kind: 'incisivo', view: 'Frente' },
  { tooth: 21, kind: 'incisivo', view: 'Frente' },
  { tooth: 31, kind: 'incisivo', view: 'Frente' },
  { tooth: 41, kind: 'incisivo', view: 'Frente' },
  { tooth: 15, kind: 'pré-molar', view: 'Direita' },
  { tooth: 35, kind: 'pré-molar', view: 'Esquerda' },
  { tooth: 16, kind: 'molar', view: 'Direita' },
  { tooth: 36, kind: 'molar', view: 'Esquerda' }
]
for (const { tooth, kind, view } of BUCCAL) {
  test(`tocar no ${kind} ${tooth} na vista ${view.toLowerCase()} seleciona a face buccal`, async ({ page }) => {
    await openBench(page)
    await page.getByRole('tab', { name: view, exact: true }).click()
    const { x, y } = await settledToothPoint(page, tooth)
    await page.mouse.click(x, y)
    await expect(page.getByTestId('last-select')).toHaveText(`Dente ${tooth}, face buccal`)
  })
}

test('o botão direito não seleciona o dente', async ({ page }) => {
  await openBench(page)
  const { x, y } = await settledToothPoint(page, 11)
  await page.mouse.click(x, y, { button: 'right' })
  await page.mouse.click(x, y, { button: 'middle' })
  await expect(page.getByTestId('last-select')).toHaveText('Nenhum dente selecionado')
  // O mesmo ponto, com o botão principal, seleciona: o ponto estava mesmo sobre o dente.
  await page.mouse.click(x, y)
  await expect(page.getByTestId('last-select')).toHaveText(/^Dente 11/)
})

test('com a câmera parada, redesenhar não relê a GPU para conferir os glifos', async ({ page }) => {
  await openBench(page)
  await page.evaluate(() => {
    const w = window as unknown as { __reads: number }
    w.__reads = 0
    for (const C of [WebGL2RenderingContext, WebGLRenderingContext]) {
      const proto = C.prototype as unknown as { readPixels: (...args: unknown[]) => unknown }
      const original = proto.readPixels
      proto.readPixels = function (this: unknown, ...args: unknown[]) {
        w.__reads++
        return original.apply(this, args)
      }
    }
  })
  const reads = () => page.evaluate(() => (window as unknown as { __reads: number }).__reads)
  const reset = () => page.evaluate(() => {
    (window as unknown as { __reads: number }).__reads = 0
  })

  // Mudar a vista muda quem está à frente: a primeira imagem parada lê a GPU.
  await page.getByRole('tab', { name: 'Frente', exact: true }).click()
  await settledToothPoint(page, 11)
  await expect.poll(reads).toBeGreaterThan(0)

  // Ligar e desligar os números redesenha o quadro sem mudar a resposta: nenhuma leitura nova.
  await reset()
  await page.getByRole('switch', { name: 'Números' }).click()
  await page.getByRole('switch', { name: 'Números' }).click()
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  expect(await reads()).toBe(0)
})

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

// Ausente e com implante não têm estrutura natural: o botão fica desligado e explica.
for (const { tooth, why } of [{ tooth: 24, why: 'ausente' }, { tooth: 36, why: 'com implante' }, { tooth: 46, why: 'com implante existente' }]) {
  test(`dente ${tooth} ${why} não abre a estrutura`, async ({ page }) => {
    await openBench(page)
    await selectOcclusal(page, tooth)
    await expect(page.getByTestId('structure-open')).toBeDisabled()
    await expect(page.getByTestId('structure-unavailable')).toBeVisible()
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
      await settledToothPoint(page, 11)
      await page.screenshot({ path: testInfo.outputPath(`odontogram3d-${name}-${mode}.png`), fullPage: true })
      expect(errors).toEqual([])
    })
  }
}

// Ficha do paciente com a API simulada no navegador (como em auth.spec.ts). A navegação até a
// ficha é do lado do cliente: um `goto` direto faria o SSR chamar a API real.
type Mark = { id: string, tooth: number, surface: string | null, kind: string, status: string, created_at: string, updated_at: string }

async function openChart(page: Page, role: 'admin' | 'reception' = 'admin') {
  const user = { id: 'u1', name: 'Ana', email: 'admin@demo.odontoluna.dev', role, cro: null }
  const now = '2026-11-11T12:00:00Z'
  const patient = {
    id: 'p1', full_name: 'Paciente Demo', social_name: null, cpf: null, birth_date: '1990-01-01', sex: null,
    phone: null, whatsapp: null, email: null, zip_code: null, street: null, number: null, complement: null,
    district: null, city: null, state: null, notes: null, archived_at: null, created_at: now, updated_at: now
  }
  const marks: Mark[] = []
  const puts: unknown[] = []
  const json = (body: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(body) })
  await page.route('**/api/v1/**', async (route) => {
    const req = route.request()
    const path = new URL(req.url()).pathname.replace('/api/v1', '')
    if (req.method() === 'OPTIONS') return route.fulfill({ status: 204 })
    if (path === '/auth/login') {
      return route.fulfill(json({ data: { access_token: 'a', refresh_token: 'r', expires_in: 900, user } }))
    }
    if (path === '/me') return route.fulfill(json({ data: { user, clinic: { id: 'c1', trade_name: 'Clínica Demo' } } }))
    if (path === '/patients/p1') return route.fulfill(json({ data: patient }))
    if (path === '/patients/p1/odontogram' && req.method() === 'GET') return route.fulfill(json({ data: marks }))
    if (path === '/patients/p1/odontogram/marks' && req.method() === 'PUT') {
      const input = req.postDataJSON() as Omit<Mark, 'id' | 'created_at' | 'updated_at'>
      puts.push(input)
      marks.push({ id: `m${marks.length + 1}`, ...input, created_at: now, updated_at: now })
      return route.fulfill(json({ data: marks.at(-1) }))
    }
    if (path.endsWith('/history')) return route.fulfill(json({ data: [], meta: { page: 1, page_size: 50, total: 0 } }))
    return route.fulfill(json({ data: [], meta: { page: 1, page_size: 20, total: 0 } }))
  })

  await gotoHydrated(page, '/login')
  await page.getByLabel('E-mail').fill(user.email)
  await page.getByLabel('Senha').fill('demo1234')
  await page.getByRole('button', { name: 'Entrar' }).click()
  await expect(page).toHaveURL(/\/$/)
  await page.evaluate(() => (window as unknown as { useNuxtApp: () => { $router: { push: (to: string) => void } } })
    .useNuxtApp().$router.push('/patients/p1?tab=odontogram'))
  await expect(page.getByTestId('patient-odontogram')).toBeVisible()
  return { puts }
}

/** Clica em pontos do palco até algum acertar um dente e o painel abrir. */
async function touchAnyTooth(page: Page) {
  const box = (await page.getByTestId('odontogram-3d-canvas').boundingBox())!
  for (const fy of [0.5, 0.45, 0.55, 0.4, 0.6, 0.35, 0.65]) {
    for (const fx of [0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8]) {
      await page.mouse.click(box.x + box.width * fx, box.y + box.height * fy)
      if (await page.getByTestId('tooth-panel').isVisible()) return
    }
  }
  throw new Error('nenhum clique no palco acertou um dente')
}

test.describe('ficha do paciente, vista 3D (API simulada)', () => {
  test('dente no 3D abre o painel com a face em foco e marcar a face repinta o 3D', async ({ page }) => {
    const { puts } = await openChart(page)
    await page.getByRole('tab', { name: '3D', exact: true }).click()
    await expect(page.getByTestId('odontogram-3d-canvas')).toBeVisible()
    await expect(page.getByText('Gerando o crânio…')).toBeHidden({ timeout: 20_000 })
    await page.getByRole('tab', { name: 'Superior', exact: true }).click()
    await settledCanvas(page.getByTestId('odontogram-3d-canvas'))
    await touchAnyTooth(page)
    await expect(page.locator('[data-testid^="face-"][aria-pressed=true]')).toHaveCount(1)

    const canvas = page.getByTestId('odontogram-3d-canvas')
    const before = await canvas.screenshot()
    await page.locator('[data-testid^="face-"][aria-pressed=true]').click()
    await expect.poll(() => puts.length).toBe(1)
    await expect.poll(async () => Buffer.compare(before, await canvas.screenshot())).not.toBe(0)
  })

  test('dentição decídua: estado vazio, e "Ver permanentes" volta ao 3D', async ({ page }) => {
    await openChart(page)
    await page.getByRole('tab', { name: '3D', exact: true }).click()
    await page.getByRole('tab', { name: 'Decíduos', exact: true }).click()
    await expect(page.getByTestId('odontogram-3d-permanent-only')).toContainText('A vista 3D mostra só os dentes permanentes')
    await page.getByTestId('show-permanent').click()
    await expect(page.getByTestId('odontogram-3d-canvas')).toBeVisible()
  })

  test('a recepção seleciona no 3D e vê o painel sem os controles de edição', async ({ page }) => {
    await openChart(page, 'reception')
    await page.getByRole('tab', { name: '3D', exact: true }).click()
    await expect(page.getByText('Gerando o crânio…')).toBeHidden({ timeout: 20_000 })
    await page.getByTestId('tooth-label-11').click()
    await expect(page.getByTestId('tooth-panel')).toBeVisible()
    await expect(page.getByTestId('state-present')).toHaveCount(0)
    await expect(page.locator('[data-testid^="face-"]')).toHaveCount(0)
  })

  test('a apresentação abre na vista ativa', async ({ page }) => {
    await openChart(page)
    await page.getByTestId('open-presentation').click()
    const presentation = page.getByTestId('odontogram-presentation')
    await expect(presentation).toBeVisible()
    await expect(presentation.getByTestId('odontogram-3d')).toHaveCount(0)
    await page.getByTestId('close-presentation').click()

    await page.getByRole('tab', { name: '3D', exact: true }).click()
    await page.getByTestId('open-presentation').click()
    await expect(presentation.getByTestId('odontogram-3d-canvas')).toBeVisible()
    await expect(presentation).toContainText('O modelo 3D é ilustrativo.')
  })
})

// Medição em aparelho real (O3D-10): o painel só existe com ?perf=1.
test('sem ?perf=1 o painel de medição não aparece', async ({ page }) => {
  await openBench(page)
  await expect(page.getByTestId('perf-panel')).toHaveCount(0)
})

test('?perf=1 mostra os tempos, mede o giro e copia a linha da tabela', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  const errors = await openBench(page, 'light', '?perf=1')
  await expect(page.getByTestId('perf-panel')).toBeVisible()
  // Com o osso pronto, os dois tempos têm valor e a malha aparece entre parênteses.
  await expect(page.getByTestId('perf-teeth')).toHaveText(/^\d+,\d{2} s$/)
  await expect(page.getByTestId('perf-bone')).toHaveText(/^\d+,\d{2} s \(malha \d+,\d{2} s\)$/)
  await expect(page.getByTestId('perf-run-spin')).toHaveText('Medir giro (3 s)')
  await expect(page.getByTestId('perf-device')).toContainText('WebGL')

  await page.getByTestId('perf-run-spin').click()
  // O giro registra quadros: a linha ganha "q/s".
  await expect(page.getByTestId('perf-line')).toContainText('q/s', { timeout: 15_000 })

  await page.getByTestId('perf-name').fill('Teste | Chromium')
  await expect(page.getByTestId('perf-line')).toContainText('| Teste / Chromium |')
  await page.getByTestId('perf-copy').click()
  const copied = await page.evaluate(() => navigator.clipboard.readText())
  expect(copied).toContain('| Aparelho | Dentes | Osso | Giro | Contexto |')
  expect(copied).toContain('| Teste / Chromium |')
  expect(errors).toEqual([])
})

test('a vista se refaz sozinha depois de perder o contexto WebGL', async ({ page }) => {
  const errors = await openBench(page, 'light', '?perf=1')
  const canvas = page.getByTestId('odontogram-3d-canvas')
  expect((await canvas.screenshot()).length).toBeGreaterThan(20_000)

  await page.getByTestId('perf-run-context').click()
  await expect(page.getByTestId('perf-line')).toContainText('voltou em', { timeout: 15_000 })
  await expect(page.getByTestId('odontogram-3d-unsupported')).toHaveCount(0)
  // Depois de restaurar, o palco volta a ter a cena (não fica em branco).
  await page.waitForTimeout(300)
  expect((await canvas.screenshot()).length).toBeGreaterThan(20_000)
  // E continua interativo: tocar num número seleciona o dente.
  await page.getByTestId('tooth-label-11').click()
  await expect(page.getByTestId('last-select')).toHaveText('Dente 11')
  expect(errors).toEqual([])
})
