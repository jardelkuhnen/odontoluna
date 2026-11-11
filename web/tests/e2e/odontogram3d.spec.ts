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
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()) })
  page.on('pageerror', e => errors.push(String(e)))
  await page.addInitScript((m) => { localStorage.setItem('nuxt-color-mode', m) }, mode)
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
    await page.waitForTimeout(400)
    await touchAnyTooth(page)
    await expect(page.locator('[data-testid^="face-"][aria-pressed=true]')).toHaveCount(1)

    const canvas = page.getByTestId('odontogram-3d-canvas')
    const before = await canvas.screenshot()
    await page.locator('[data-testid^="face-"][aria-pressed=true]').click()
    await expect.poll(() => puts.length).toBe(1)
    await page.waitForTimeout(400)
    expect(Buffer.compare(before, await canvas.screenshot())).not.toBe(0)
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
  })
})
