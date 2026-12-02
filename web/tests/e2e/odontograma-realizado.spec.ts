import { expect, test, type APIRequestContext, type Page } from '@playwright/test'

// JBK-191: "Marcar como realizado" no painel do dente (API de verdade, com o
// seed de demonstração). Cada teste cadastra o próprio paciente pela API e
// cria a marcação planejada; nada depende do odontograma do seed.
//
//   E2E_REAL_API=1 E2E_BASE_URL=http://localhost:3000 E2E_API_URL=http://localhost:8080/api/v1 \
//     TEST_PASSWORD=... npm run e2e -- odontograma-realizado
// Com E2E_SHOTS=<pasta>, guarda os prints de cada passo.
const realApi = !!process.env.E2E_REAL_API
const password = process.env.TEST_PASSWORD ?? ''
const apiURL = process.env.E2E_API_URL ?? 'http://localhost:8080/api/v1'
const shots = process.env.E2E_SHOTS

test.skip(!realApi || !password, 'Precisa de E2E_REAL_API=1 e TEST_PASSWORD (API de verdade com o seed de demonstração).')

const VIEWPORTS = [
  { name: 'desktop', width: 1440, height: 900 },
  { name: 'celular', width: 390, height: 844 }
] as const

async function login(page: Page, email: string): Promise<string> {
  await page.goto('/login')
  await page.waitForLoadState('networkidle')
  await page.getByLabel('E-mail').fill(email)
  await page.getByLabel('Senha').fill(password)
  await page.getByRole('button', { name: 'Entrar' }).click()
  await expect(page).not.toHaveURL(/\/login/)
  const cookie = (await page.context().cookies()).find(c => c.name === 'access_token')
  return decodeURIComponent(cookie!.value).replace(/^"|"$/g, '')
}

/** Cliente da API com o token da sessão do navegador. */
function api(request: APIRequestContext, token: string) {
  const headers = { Authorization: `Bearer ${token}` }
  const call = async <T>(method: string, path: string, data?: unknown, status = 200) => {
    const r = await request.fetch(apiURL + path, { method, headers, data })
    expect(r.status(), `${method} ${path}: ${await r.text()}`).toBe(status)
    return r.status() === 204 ? (undefined as T) : ((await r.json()).data as T)
  }
  return {
    get: <T>(path: string) => call<T>('GET', path),
    post: <T>(path: string, data?: unknown, status = 201) => call<T>('POST', path, data, status),
    put: <T>(path: string, data: unknown) => call<T>('PUT', path, data)
  }
}

type Mark = { id: string, status: string, surface: string | null, kind: string }

/** Paciente novo com uma cárie oclusal planejada no 16 e uma consulta futura dele. */
async function setup(request: APIRequestContext, token: string, tag: string) {
  const a = api(request, token)
  const run = `${tag} QA-${Date.now()}`
  const patient = await a.post<{ id: string }>('/patients', { full_name: `Odonto ${run}` })
  const me = await a.get<{ user: { id: string } }>('/me')
  const rooms = await a.get<Array<{ id: string }>>('/rooms')
  // Horário longe da agenda do seed, com minuto aleatório para não colidir entre rodadas.
  const start = new Date(Date.UTC(2031, 0, 6 + Math.floor(Math.random() * 300), 12, Math.floor(Math.random() * 11) * 5))
  const appointment = await a.post<{ id: string }>('/appointments', {
    patient_id: patient.id, dentist_id: me.user.id, room_id: rooms[0]!.id,
    starts_at: start.toISOString(), ends_at: new Date(start.getTime() + 5 * 60_000).toISOString()
  })
  const mark = await a.put<Mark>(`/patients/${patient.id}/odontogram/marks`, {
    tooth: 16, surface: 'occlusal', kind: 'cavity', status: 'planned'
  })
  return { a, patient: patient.id, appointment: appointment.id, mark }
}

async function hydrated(page: Page) {
  await page.waitForFunction(() => {
    const w = window as unknown as { useNuxtApp?: () => { isHydrating?: boolean } }
    return w.useNuxtApp?.().isHydrating === false
  })
}

/** Abre a aba Odontograma (vista Compacta) e o painel do dente 16. */
async function openTooth16(page: Page, path: string) {
  await page.goto(path)
  await expect(page.getByTestId('patient-odontogram')).toBeVisible()
  await hydrated(page)
  await page.getByRole('tab', { name: 'Compacta' }).click()
  await page.getByTestId('tooth-16').click()
  await expect(page.getByTestId('tooth-panel')).toBeVisible()
}

async function shot(page: Page, name: string) {
  if (shots) await page.screenshot({ path: `${shots}/${name}.png`, fullPage: true })
}

for (const vp of VIEWPORTS) {
  test.describe(`${vp.name} ${vp.width}×${vp.height}`, () => {
    test.use({ viewport: { width: vp.width, height: vp.height }, hasTouch: vp.name === 'celular' })

    test('um clique leva a cárie planejada a existente, com a consulta no histórico', async ({ page, request }) => {
      const errors: string[] = []
      page.on('console', m => m.type() === 'error' && errors.push(m.text()))
      const token = await login(page, 'dentista@demo.odontoluna.dev')
      const s = await setup(request, token, vp.name)

      await openTooth16(page, `/patients/${s.patient}?tab=odontogram&appointment=${s.appointment}`)
      const tooth = page.getByTestId('tooth-16')
      const marks = page.getByTestId('tooth-marks')
      await expect(tooth).toHaveAttribute('aria-label', /Cárie · Oclusal \(Planejado\)/)
      await expect(marks).toContainText('Planejado')
      // Desenho: a face oclusal usa o padrão da cárie planejada (vermelho).
      await expect(tooth.locator('[fill="url(#odo-cavity-planned)"]')).toHaveCount(1)
      await shot(page, `${vp.name}-1-planejado`)

      await page.getByRole('button', { name: 'Marcar Cárie · Oclusal como realizado' }).click()

      // Sem modal: a marcação vira existente (azul), mesma face e tipo.
      await expect(marks).toContainText('Cárie · Oclusal')
      await expect(marks).toContainText('Existente')
      await expect(marks).not.toContainText('Planejado')
      await expect(page.getByTestId('mark-perform')).toHaveCount(0)
      await expect(tooth).toHaveAttribute('aria-label', /Cárie · Oclusal \(Existente\)/)
      await expect(tooth.locator('[fill="url(#odo-cavity-existing)"]')).toHaveCount(1)
      await expect(tooth.locator('[fill="url(#odo-cavity-planned)"]')).toHaveCount(0)
      const timeline = page.getByTestId('tooth-timeline').locator('li').first()
      await expect(timeline).toContainText('Cárie · Oclusal · Planejado → Existente')
      await expect(timeline).toContainText('na consulta')
      await expect(timeline).toContainText('Mariana Costa Oliveira')
      await shot(page, `${vp.name}-2-existente`)

      const after = await s.a.get<Mark[]>(`/patients/${s.patient}/odontogram`)
      expect(after).toEqual([expect.objectContaining({ id: s.mark.id, status: 'existing', surface: 'occlusal', kind: 'cavity' })])
      expect(errors).toEqual([])
    })

    test('marcação já realizada responde 409 e a tela avisa', async ({ page, request }) => {
      const token = await login(page, 'dentista@demo.odontoluna.dev')
      const s = await setup(request, token, vp.name)
      await openTooth16(page, `/patients/${s.patient}?tab=odontogram`)
      await expect(page.getByTestId('mark-perform')).toBeVisible()

      // Outra aba (aqui, a API) realiza antes; a 2ª vez é 409, sem evento novo.
      await s.a.post(`/patients/${s.patient}/odontogram/marks/${s.mark.id}/perform`, undefined, 200)
      const again = await request.post(`${apiURL}/patients/${s.patient}/odontogram/marks/${s.mark.id}/perform`, {
        headers: { Authorization: `Bearer ${token}` }
      })
      expect(again.status()).toBe(409)

      const conflict = page.waitForResponse(r => r.url().endsWith('/perform') && r.status() === 409)
      await page.getByTestId('mark-perform').click()
      await conflict
      await expect(page.getByText('Só uma marcação planejada pode ser marcada como realizada', { exact: true })).toBeVisible()
      await shot(page, `${vp.name}-3-conflito-409`)
      const history = await s.a.get<unknown[]>(`/patients/${s.patient}/odontogram/teeth/16/history`)
      expect(history).toHaveLength(2)
    })

    test('recepção vê a marcação planejada sem o botão e recebe 403 na API', async ({ page, request }) => {
      const dentistToken = await login(page, 'dentista@demo.odontoluna.dev')
      const s = await setup(request, dentistToken, vp.name)
      await page.context().clearCookies()

      const token = await login(page, 'recepcao@demo.odontoluna.dev')
      await openTooth16(page, `/patients/${s.patient}?tab=odontogram`)
      await expect(page.getByTestId('tooth-marks')).toContainText('Planejado')
      await expect(page.getByTestId('mark-perform')).toHaveCount(0)
      await shot(page, `${vp.name}-4-recepcao`)

      const r = await request.post(`${apiURL}/patients/${s.patient}/odontogram/marks/${s.mark.id}/perform`, {
        headers: { Authorization: `Bearer ${token}` }
      })
      expect(r.status()).toBe(403)
    })
  })
}
