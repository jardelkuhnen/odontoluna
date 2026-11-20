import { describe, expect, it } from 'vitest'
import {
  formatCEP, formatCNPJ, formatCPF, formatDate, formatDateTime, formatMoney, formatPhone, maskCPF
} from '~/utils/format'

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

describe('formatCPF', () => {
  it.each([
    ['52998224725', '529.982.247-25'],
    ['00000000191', '000.000.001-91'],
    ['5299822472', '5299822472'], // curto: como veio
    ['529982247251', '529982247251'], // longo
    ['529.982.247-25', '529.982.247-25'],
    ['', ''],
    [null, ''],
    [undefined, '']
  ])('%s → %s', (value, expected) => {
    expect(formatCPF(value)).toBe(expected)
  })
})

describe('maskCPF', () => {
  it.each([
    ['12345678909', '***.456.789-**'],
    ['52998224725', '***.982.247-**'],
    ['00000000191', '***.000.001-**'],
    ['5299822472', ''], // curto: nunca devolve o valor cru
    ['529982247251', ''], // longo
    ['529.982.247-25', ''], // já formatado: não é o formato da API
    ['abcdefghijk', ''],
    ['', ''],
    [null, ''],
    [undefined, '']
  ])('%s → %s', (value, expected) => {
    expect(maskCPF(value)).toBe(expected)
  })

  it('não expõe o início nem os dígitos verificadores', () => {
    const masked = maskCPF('12345678909')
    expect(masked).not.toContain('123')
    expect(masked).not.toContain('09')
  })
})

describe('formatCNPJ', () => {
  it.each([
    ['11222333000181', '11.222.333/0001-81'],
    ['12ABC34501DE35', '12.ABC.345/01DE-35'], // alfanumérico (IN RFB 2.229/2024)
    ['12ABC34501DEXX', '12ABC34501DEXX'], // dígitos verificadores são números
    ['1122233300018', '1122233300018'],
    ['112223330001811', '112223330001811'],
    ['', ''],
    [null, '']
  ])('%s → %s', (value, expected) => {
    expect(formatCNPJ(value)).toBe(expected)
  })
})

describe('formatCEP', () => {
  it.each([
    ['01310100', '01310-100'],
    ['0131010', '0131010'],
    ['013101000', '013101000'],
    ['', ''],
    [undefined, '']
  ])('%s → %s', (value, expected) => {
    expect(formatCEP(value)).toBe(expected)
  })
})

describe('formatPhone', () => {
  it.each([
    ['11987654321', '(11) 98765-4321'],
    ['1134567890', '(11) 3456-7890'],
    ['5511987654321', '(11) 98765-4321'], // com o país, como a API guarda
    ['551134567890', '(11) 3456-7890'],
    ['55987654321', '(55) 98765-4321'], // DDD 55 sem o país
    ['5611987654321', '5611987654321'],
    ['113456789', '113456789'],
    ['119876543210', '119876543210'],
    ['', ''],
    [null, '']
  ])('%s → %s', (value, expected) => {
    expect(formatPhone(value)).toBe(expected)
  })
})

describe('formatDate', () => {
  it.each([
    ['1988-03-12', '12/03/1988'], // data sem hora: sem conversão de fuso
    ['2026-01-01', '01/01/2026'],
    ['2026-03-13T02:00:00Z', '12/03/2026'], // 23h do dia 12 em São Paulo
    ['2026-03-12T15:00:00Z', '12/03/2026'],
    ['ontem', 'ontem'],
    ['x1988-03-12', 'x1988-03-12'], // não é data sem hora nem instante
    ['', ''],
    [null, '']
  ])('%s → %s', (value, expected) => {
    expect(formatDate(value)).toBe(expected)
  })
})

describe('formatDateTime', () => {
  it.each([
    ['2026-03-12T17:30:00Z', '12/03/2026 14:30'],
    ['2026-03-13T02:05:00Z', '12/03/2026 23:05'],
    ['2026-03-12T14:30:00-03:00', '12/03/2026 14:30'],
    ['agora', 'agora'],
    ['', ''],
    [undefined, '']
  ])('%s → %s', (value, expected) => {
    expect(formatDateTime(value)).toBe(expected)
  })
})
