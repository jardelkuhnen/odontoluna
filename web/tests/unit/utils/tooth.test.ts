import { describe, expect, it } from 'vitest'
import { isValidTooth } from '~/composables/useQuotes'
import { toothGroups } from '~/utils/tooth'

describe('toothGroups', () => {
  it('lista os quadrantes 1–4 (permanentes) e 5–8 (decíduos), nessa ordem', () => {
    expect(toothGroups().map(g => g.teeth[0])).toEqual(['11', '21', '31', '41', '51', '61', '71', '81'])
  })

  it('permanentes têm 8 dentes por quadrante e decíduos 5', () => {
    expect(toothGroups().map(g => g.teeth.length)).toEqual([8, 8, 8, 8, 5, 5, 5, 5])
    expect(toothGroups()[0]!.teeth).toEqual(['11', '12', '13', '14', '15', '16', '17', '18'])
    expect(toothGroups()[7]!.teeth).toEqual(['81', '82', '83', '84', '85'])
  })

  it('nomeia o grupo com dentição, lado e faixa', () => {
    expect(toothGroups().map(g => g.label)).toEqual([
      'Permanentes · Superior direito (11–18)',
      'Permanentes · Superior esquerdo (21–28)',
      'Permanentes · Inferior esquerdo (31–38)',
      'Permanentes · Inferior direito (41–48)',
      'Decíduos · Superior direito (51–55)',
      'Decíduos · Superior esquerdo (61–65)',
      'Decíduos · Inferior esquerdo (71–75)',
      'Decíduos · Inferior direito (81–85)'
    ])
  })

  it('cobre exatamente os códigos que a validação FDI aceita', () => {
    const listed = toothGroups().flatMap(g => g.teeth)
    const accepted = Array.from({ length: 100 }, (_, n) => String(n).padStart(2, '0')).filter(isValidTooth)
    expect(listed).toEqual(accepted)
    expect(new Set(listed).size).toBe(52)
  })
})
