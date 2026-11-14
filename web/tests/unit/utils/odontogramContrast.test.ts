import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

// WCAG 1.4.11: componente gráfico precisa de 3:1 contra o que o cerca.
const MIN_RATIO = 3

const css = readFileSync(fileURLToPath(new URL('../../../app/assets/css/tokens.css', import.meta.url)), 'utf8')

/** Declarações `--nome: #RRGGBB` do bloco que começa em `selector {`. */
function tokensOf(selector: string): Record<string, string> {
  const start = css.indexOf(`${selector} {`)
  const body = css.slice(start, css.indexOf('\n}', start))
  return Object.fromEntries([...body.matchAll(/(--[\w-]+):\s*(#[0-9A-Fa-f]{6})\b/g)].map(m => [m[1]!, m[2]!]))
}

const themes = {
  claro: tokensOf(':root'),
  escuro: { ...tokensOf(':root'), ...tokensOf('.dark') }
}

function luminance(hex: string): number {
  const channel = (shift: number) => {
    const v = (parseInt(hex.slice(1), 16) >> shift & 255) / 255
    return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * channel(16) + 0.7152 * channel(8) + 0.0722 * channel(0)
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number]
  return (hi + 0.05) / (lo + 0.05)
}

describe('contrast', () => {
  it('preto contra branco é 21:1 e a razão é simétrica', () => {
    expect(contrast('#000000', '#FFFFFF')).toBeCloseTo(21, 5)
    expect(contrast('#FFFFFF', '#000000')).toBeCloseTo(21, 5)
    expect(contrast('#777777', '#777777')).toBe(1)
  })

  it('reproduz as medidas da issue JBK-125 para os valores antigos', () => {
    expect(contrast('#7DD3FC', '#E9E0D2')).toBeCloseTo(1.27, 2)
    expect(contrast('#F87171', '#E9E0D2')).toBeCloseTo(2.12, 2)
    expect(contrast('#0284C7', '#FFFBF4')).toBeCloseTo(3.97, 2)
    expect(contrast('#DC2626', '#FFFBF4')).toBeCloseTo(4.68, 2)
  })
})

describe.each(Object.entries(themes))('cores de marcação no tema %s', (_, tokens) => {
  // Dente (todas as vistas), fundo do palco (3D, apresentação) e superfície (Compacta).
  const backgrounds = ['--color-odo-tooth', '--color-odo-canvas', '--color-surface']

  it.each(['--color-odo-existing', '--color-odo-planned'])('%s tem 3:1 contra dente, fundo e superfície', (name) => {
    expect(tokens[name], `${name} definido como hex`).toBeDefined()
    for (const bg of backgrounds) {
      expect(contrast(tokens[name]!, tokens[bg]!), `${name} contra ${bg}`).toBeGreaterThanOrEqual(MIN_RATIO)
    }
  })

  it('existente e planejada continuam cores diferentes', () => {
    expect(tokens['--color-odo-existing']).not.toBe(tokens['--color-odo-planned'])
  })
})
