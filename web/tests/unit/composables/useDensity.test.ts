import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockNuxtImport } from '@nuxt/test-utils/runtime'
import { useDensity } from '~/composables/useDensity'

mockNuxtImport('useCookie', original => vi.fn(original))
mockNuxtImport('useHead', original => vi.fn(original))

function mockViewport(narrow: boolean) {
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: narrow && query === '(max-width: 1023px)',
    media: query
  }))
}

function htmlClasses() {
  return [...document.documentElement.classList].filter(c => c.startsWith('density-'))
}

function setCookie(value: string, extra = '') {
  document.cookie = `ui:density=${value}; path=/${extra}`
}

function savedCookie() {
  return decodeURIComponent(document.cookie).match(/ui:density=(\w+)/)?.[1]
}

describe('useDensity', () => {
  beforeEach(() => {
    clearNuxtState('ui:density', { reset: false })
    setCookie('', '; expires=Thu, 01 Jan 1970 00:00:00 GMT')
    document.documentElement.classList.remove('density-comfortable', 'density-compact')
    vi.mocked(useCookie).mockClear()
    vi.mocked(useHead).mockClear()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('começa confortável sem cookie', () => {
    expect(useDensity().density.value).toBe('comfortable')
  })

  it.each([
    ['compact', 'compact'],
    ['comfortable', 'comfortable'],
    ['', 'comfortable'],
    ['qualquer', 'comfortable']
  ])('cookie "%s" → %s', (saved, expected) => {
    setCookie(saved)
    expect(useDensity().density.value).toBe(expected)
  })

  it('guarda o cookie por um ano, SameSite=Lax', () => {
    useDensity()
    expect(useCookie).toHaveBeenCalledWith('ui:density', {
      sameSite: 'lax',
      maxAge: 31_536_000
    })
  })

  it('liga a classe do <html> no head (SSR)', () => {
    const { setDensity } = useDensity()
    const input = vi.mocked(useHead).mock.calls[0]![0] as { htmlAttrs: { class: () => string } }
    expect(input.htmlAttrs.class()).toBe('density-comfortable')
    setDensity('compact')
    expect(input.htmlAttrs.class()).toBe('density-compact')
  })

  it('setDensity grava estado, cookie e classe do <html>', async () => {
    const { density, setDensity } = useDensity()
    setDensity('compact')
    await nextTick()
    expect(density.value).toBe('compact')
    expect(savedCookie()).toBe('compact')
    expect(htmlClasses()).toEqual(['density-compact'])
  })

  it('toggle alterna entre os dois modos', () => {
    const { density, toggle } = useDensity()
    toggle()
    expect(density.value).toBe('compact')
    expect(htmlClasses()).toEqual(['density-compact'])
    toggle()
    expect(density.value).toBe('comfortable')
    expect(htmlClasses()).toEqual(['density-comfortable'])
    toggle()
    expect(htmlClasses()).toEqual(['density-compact'])
  })

  it('init mantém a escolha em tela larga', () => {
    mockViewport(false)
    const { density, setDensity, init } = useDensity()
    setDensity('compact')
    document.documentElement.classList.remove('density-compact')
    init()
    expect(density.value).toBe('compact')
    expect(htmlClasses()).toEqual(['density-compact'])
  })

  it('init força confortável em tela estreita', () => {
    mockViewport(true)
    const { density, setDensity, init } = useDensity()
    setDensity('compact')
    init()
    expect(density.value).toBe('comfortable')
    expect(htmlClasses()).toEqual(['density-comfortable'])
  })
})
