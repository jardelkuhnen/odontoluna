import { describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import SettingsIndex from '~/pages/settings/index.vue'

describe('Configurações (hub)', () => {
  it('mostra o cartão Estoque que abre a tela de estoque existente', async () => {
    const w = await mountSuspended(SettingsIndex)
    const link = w.findAll('a').find(a => a.text().includes('Estoque'))
    expect(link).toBeDefined()
    expect(link!.attributes('href')).toBe('/inventory')
  })

  it('mostra o atendimento automático com prazo e provedor', async () => {
    const w = await mountSuspended(SettingsIndex)
    const link = w.findAll('a').find(a => a.text().includes('Atendimento automático'))
    expect(link).toBeDefined()
    expect(link!.text()).toMatch(/Prazo para cancelar ou remarcar/)
    expect(link!.attributes('href')).toBe('/settings/attendance')
  })

  it('mantém o Estoque ao lado do Catálogo', async () => {
    const w = await mountSuspended(SettingsIndex)
    const titles = w.findAll('h2').map(h => h.text())
    expect(titles.indexOf('Estoque')).toBe(titles.indexOf('Catálogo') + 1)
  })
})
