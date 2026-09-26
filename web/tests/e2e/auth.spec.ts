import { expect, test, type Page } from '@playwright/test'

// Login, página protegida e logout. Por padrão a API é simulada no navegador
// (só chamadas do cliente). Com E2E_REAL_API=1 usa a API de verdade com o seed
// de demonstração, inclusive recarregando a página (SSR chama /me).
const realApi = !!process.env.E2E_REAL_API

const user = { id: 'u1', name: 'Ana Admin', email: 'admin@demo.odontoluna.dev', role: 'admin', cro: null }
const clinic = { id: 'c1', trade_name: 'Clínica Sorriso Demo' }

async function mockApi(page: Page) {
  const json = (body: unknown, status = 200) => ({
    status,
    contentType: 'application/json',
    body: JSON.stringify(body)
  })
  const session = { access_token: 'access-1', refresh_token: 'refresh-1', expires_in: 900, user }
  const calls: string[] = []
  await page.route('**/api/v1/**', async (route) => {
    const req = route.request()
    const path = new URL(req.url()).pathname.replace('/api/v1', '')
    calls.push(`${req.method()} ${path}`)
    if (req.method() === 'OPTIONS') return route.fulfill({ status: 204 })
    if (path === '/auth/login') {
      const { password } = req.postDataJSON() as { password: string }
      return route.fulfill(password === 'demo1234'
        ? json({ data: session })
        : json({ error: { code: 'invalid_credentials', message: 'E-mail ou senha inválidos' } }, 401))
    }
    if (path === '/me') return route.fulfill(json({ data: { user, clinic } }))
    if (path === '/auth/logout') return route.fulfill({ status: 204 })
    return route.fulfill(json({ error: { code: 'not_found', message: 'Registro não encontrado' } }, 404))
  })
  return calls
}

async function hydrated(page: Page) {
  await page.waitForFunction(() => {
    const w = window as unknown as { useNuxtApp?: () => { isHydrating?: boolean } }
    return w.useNuxtApp?.().isHydrating === false
  })
}

async function login(page: Page, password: string) {
  await page.getByLabel('E-mail').fill('admin@demo.odontoluna.dev')
  await page.getByLabel('Senha').fill(password)
  await page.getByRole('button', { name: 'Entrar' }).click()
}

test('página protegida manda para o login e volta depois de entrar', async ({ page }) => {
  const calls = realApi ? [] : await mockApi(page)

  await page.goto('/')
  await expect(page).toHaveURL(/\/login$/)
  await hydrated(page)

  await login(page, 'senha-errada')
  await expect(page.getByRole('alert')).toHaveText('E-mail ou senha inválidos')

  await login(page, 'demo1234')
  await expect(page).toHaveURL(/\/$/)
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Olá,')
  await expect(page.getByRole('banner')).toContainText(realApi ? /\S/ : clinic.trade_name)
  await expect(page.getByRole('link', { name: 'Início' })).toBeVisible()

  if (realApi) {
    // SSR com os cookies: continua logado depois de recarregar.
    await page.reload()
    await expect(page.getByRole('heading', { level: 1 })).toContainText('Olá,')

    // Access token recusado: o SSR renova com o refresh token e segue logado.
    const [cookie] = await page.context().cookies().then(all => all.filter(c => c.name === 'access_token'))
    await page.context().addCookies([{ ...cookie!, value: 'token-invalido' }])
    await page.reload()
    await expect(page.getByRole('heading', { level: 1 })).toContainText('Olá,')
    const renewed = await page.context().cookies().then(all => all.find(c => c.name === 'access_token'))
    expect(renewed?.value).not.toBe('token-invalido')
    await hydrated(page)
  }

  await page.getByRole('button', { name: 'Sair' }).click()
  await expect(page).toHaveURL(/\/login$/)
  if (!realApi) expect(calls).toContain('POST /auth/logout')

  // Sem sessão, a página protegida volta a exigir login.
  await page.goto('/')
  await expect(page).toHaveURL(/\/login$/)
})

test('login guarda a página pedida em ?redirect', async ({ page }) => {
  if (!realApi) await mockApi(page)
  await page.goto('/pagina-protegida?x=1')
  await expect(page).toHaveURL(/\/login\?/)
  expect(new URL(page.url()).searchParams.get('redirect')).toBe('/pagina-protegida?x=1')
})
