import { describe, expect, it } from 'vitest'
import {
  apiHoursErrors, closedRanges, formToHours, hoursFormErrors, hoursToForm, isOutsideHours,
  newRange, openRanges, outsideHoursWarning, rangeKey, weekdayOf
} from '~/composables/useClinicHours'
import type { ClinicHour } from '~/types/api'

// 2026-10-19 é segunda-feira; 2026-10-18, domingo.
const MON = '2026-10-19'
const SUN = '2026-10-18'
const h = (weekday: number, opens_at: string, closes_at: string): ClinicHour => ({ weekday, opens_at, closes_at })
const week = [h(1, '08:00', '12:00'), h(1, '13:00', '18:00'), h(2, '08:00', '12:00')]

describe('weekdayOf', () => {
  it('0 = domingo', () => {
    expect(weekdayOf(SUN)).toBe(0)
    expect(weekdayOf(MON)).toBe(1)
    expect(weekdayOf('2026-10-24')).toBe(6)
  })
})

describe('openRanges', () => {
  it('ordena e funde faixas que se encostam ou sobrepõem', () => {
    const hours = [h(1, '13:00', '18:00'), h(1, '08:00', '12:00'), h(1, '12:00', '13:00'), h(1, '17:00', '19:00')]
    expect(openRanges(hours, 1)).toEqual([{ start: 480, end: 1140 }])
  })

  it('mantém faixas separadas', () => {
    expect(openRanges(week, 1)).toEqual([{ start: 480, end: 720 }, { start: 780, end: 1080 }])
  })

  it('ignora outros dias e faixas inválidas', () => {
    expect(openRanges([h(2, '08:00', '12:00'), h(1, '10:00', '09:00'), h(1, 'xx', '09:00')], 1)).toEqual([])
  })
})

describe('closedRanges', () => {
  it('é o complemento das faixas abertas dentro da grade', () => {
    expect(closedRanges(week, 1, 420, 1260)).toEqual([
      { start: 420, end: 480 }, { start: 720, end: 780 }, { start: 1080, end: 1260 }
    ])
  })

  it('dia sem faixa fica fechado inteiro', () => {
    expect(closedRanges(week, 0, 420, 1260)).toEqual([{ start: 420, end: 1260 }])
  })

  it('recorta pelo início e pelo fim da grade', () => {
    expect(closedRanges(week, 1, 540, 1020)).toEqual([{ start: 720, end: 780 }])
    expect(closedRanges(week, 1, 0, 480)).toEqual([{ start: 0, end: 480 }])
  })

  it('faixa aberta fora da grade não sombreia nada', () => {
    expect(closedRanges([h(1, '06:00', '23:00')], 1, 420, 1260)).toEqual([])
  })

  it('clínica sem horário cadastrado não sombreia', () => {
    expect(closedRanges([], 1, 420, 1260)).toEqual([])
  })
})

describe('isOutsideHours', () => {
  it.each([
    ['dentro da faixa', MON, 9 * 60, 10 * 60, false],
    ['ocupa a faixa toda', MON, 8 * 60, 12 * 60, false],
    ['começa antes de abrir', MON, 7 * 60 + 45, 8 * 60 + 15, true],
    ['termina depois de fechar', MON, 11 * 60 + 45, 12 * 60 + 15, true],
    ['atravessa o intervalo', MON, 11 * 60, 14 * 60, true],
    ['no intervalo', MON, 12 * 60, 12 * 60 + 30, true],
    ['dia fechado', SUN, 9 * 60, 10 * 60, true]
  ])('%s', (_, date, start, end, expected) => {
    expect(isOutsideHours(week, date, start, end)).toBe(expected)
  })

  it('sem horário cadastrado nada é fora', () => {
    expect(isOutsideHours([], SUN, 0, 60)).toBe(false)
  })
})

describe('outsideHoursWarning', () => {
  it('descreve as faixas do dia', () => {
    expect(outsideHoursWarning(week, MON, 12 * 60, 13 * 60))
      .toBe('Fora do horário de funcionamento da clínica (aberta 08:00–12:00, 13:00–18:00).')
  })

  it('descreve dia fechado', () => {
    expect(outsideHoursWarning(week, SUN, 9 * 60, 10 * 60))
      .toBe('Fora do horário de funcionamento da clínica (fechada nesse dia).')
  })

  it('dentro do horário não avisa', () => {
    expect(outsideHoursWarning(week, MON, 9 * 60, 10 * 60)).toBeNull()
  })
})

describe('formulário', () => {
  it('hoursToForm agrupa por dia, ordenado, e deixa os demais vazios', () => {
    const form = hoursToForm([h(1, '13:00', '18:00'), h(1, '08:00', '12:00')])
    expect(form[1]).toEqual([{ opens_at: '08:00', closes_at: '12:00' }, { opens_at: '13:00', closes_at: '18:00' }])
    expect(form[0]).toEqual([])
    expect(Object.keys(form)).toHaveLength(7)
  })

  it('formToHours segue a ordem da tela (segunda a domingo)', () => {
    const form = hoursToForm([h(0, '09:00', '12:00'), h(2, '08:00', '12:00'), h(1, '08:00', '12:00')])
    expect(formToHours(form).map(x => x.weekday)).toEqual([1, 2, 0])
  })

  it('newRange sugere manhã no primeiro turno e tarde nos seguintes', () => {
    expect(newRange([])).toEqual({ opens_at: '08:00', closes_at: '12:00' })
    expect(newRange([{ opens_at: '08:00', closes_at: '12:00' }])).toEqual({ opens_at: '13:00', closes_at: '18:00' })
  })
})

describe('hoursFormErrors', () => {
  it('semana válida não tem erro; encostar não é sobrepor', () => {
    expect(hoursFormErrors(hoursToForm([...week, h(3, '08:00', '12:00'), h(3, '12:00', '13:00')]))).toEqual({})
  })

  it('fechamento deve ser depois da abertura', () => {
    expect(hoursFormErrors(hoursToForm([h(1, '12:00', '12:00')])))
      .toEqual({ [rangeKey(1, 0, 'closes_at')]: 'Deve ser depois da abertura' })
  })

  it('horário vazio é inválido', () => {
    const form = hoursToForm([h(1, '08:00', '12:00')])
    form[1]![0]!.opens_at = ''
    expect(hoursFormErrors(form)).toEqual({ [rangeKey(1, 0, 'opens_at')]: 'Horário inválido' })
  })

  it('sobreposição marca a faixa que abre antes do fechamento anterior', () => {
    expect(hoursFormErrors(hoursToForm([h(1, '08:00', '12:00'), h(1, '11:00', '13:00')])))
      .toEqual({ [rangeKey(1, 1, 'opens_at')]: 'Sobrepõe outra faixa do mesmo dia' })
  })

  it('faixas de dias diferentes não se sobrepõem', () => {
    expect(hoursFormErrors(hoursToForm([h(1, '08:00', '12:00'), h(2, '08:00', '12:00')]))).toEqual({})
  })

  it('sobreposição é achada mesmo fora de ordem', () => {
    const form = hoursToForm([h(1, '08:00', '12:00')])
    form[1]!.unshift({ opens_at: '11:00', closes_at: '13:00' })
    expect(hoursFormErrors(form)).toEqual({ [rangeKey(1, 0, 'opens_at')]: 'Sobrepõe outra faixa do mesmo dia' })
  })
})

describe('apiHoursErrors', () => {
  it('traduz o índice da API para dia e posição', () => {
    // Ordem enviada: seg 08–12, seg 13–18, ter 08–12.
    const form = hoursToForm(week)
    expect(apiHoursErrors(form, { 'hours[2].closes_at': 'x', 'hours[1].opens_at': 'y' }))
      .toEqual({ [rangeKey(2, 0, 'closes_at')]: 'x', [rangeKey(1, 1, 'opens_at')]: 'y' })
  })

  it('ignora chaves desconhecidas', () => {
    expect(apiHoursErrors(hoursToForm(week), { 'hours': 'x', 'hours[9].opens_at': 'y' })).toEqual({})
  })
})
