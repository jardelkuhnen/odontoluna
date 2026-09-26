import { describe, expect, it } from 'vitest'
import { formatMoney } from '~/utils/format'

// Intl usa espaço não separável entre "R$" e o valor.
const nbsp = (s: string) => s.replace(/ /g, ' ')

describe('formatMoney', () => {
  it.each([
    [0, 'R$ 0,00'],
    [1, 'R$ 0,01'],
    [99, 'R$ 0,99'],
    [150000, 'R$ 1.500,00'],
    [987654321, 'R$ 9.876.543,21'],
    [-32050, '-R$ 320,50']
  ])('formata %i centavos como %s', (cents, expected) => {
    expect(formatMoney(cents)).toBe(nbsp(expected))
  })
})
