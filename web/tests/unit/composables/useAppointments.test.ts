import { describe, expect, it } from 'vitest'
import {
  addDays, agendaDays, agendaRange, agendaRouteQuery, agendaTitle, appointmentFormErrors, appointmentToForm,
  blockColorStyle, conflictSummary, createRange, dayColumnLabel, dentistColor, formToAppointmentInput,
  formToSchedule, fromWallClock, gridHours, isDateOnly, isFinalStatus, minutesToTime, movedStart,
  newAppointmentForm, overlapLayout, parseAgendaQuery, rescheduled, resizedEnd, scheduleConflict,
  shiftAgenda, snapToSlot, startOfWeek, timeToMinutes, toBlock, toWallClock, DEFAULT_DURATION,
  DENTIST_COLORS, NEUTRAL_COLOR, nextSteps, STEP_LABEL, signatureState, dataUrlToBase64, type AppointmentForm,
  agendaQueryShowing, appointmentAgendaPath, appointmentIdFromQuery, patientTabQuery
} from '~/composables/useAppointments'
import { ApiError } from '~/composables/useApi'
import type { Appointment, AppointmentStatus } from '~/types/api'

const appt: Appointment = {
  id: 'a1', patient_id: 'p1', patient_name: 'Maria Silva', dentist_id: 'd1', dentist_name: 'Dra. Ana',
  room_id: 'r1', room_name: 'Sala 1', starts_at: '2026-10-17T17:00:00Z', ends_at: '2026-10-17T17:45:00Z',
  status: 'scheduled', status_changed_at: '2026-10-01T00:00:00Z', reason: 'Limpeza',
  cancellation_reason: null, created_at: '2026-10-01T00:00:00Z', updated_at: '2026-10-01T00:00:00Z'
}

const validForm: AppointmentForm = {
  patientId: 'p1', date: '2026-10-17', start: '14:00', end: '14:45', roomId: 'r1', dentistId: 'd1', reason: ''
}

describe('isFinalStatus', () => {
  it.each<[AppointmentStatus, boolean]>([
    ['scheduled', false], ['confirmed', false], ['checked_in', false], ['in_treatment', false],
    ['completed', true], ['cancelled', true], ['no_show', true]
  ])('%s → %s', (status, expected) => {
    expect(isFinalStatus(status)).toBe(expected)
  })
})

describe('toWallClock', () => {
  it.each([
    ['2026-10-17T17:00:00Z', { date: '2026-10-17', minutes: 14 * 60 }],
    ['2026-10-18T02:59:00Z', { date: '2026-10-17', minutes: 23 * 60 + 59 }], // ainda dia 17 em SP
    ['2026-10-18T03:00:00Z', { date: '2026-10-18', minutes: 0 }],
    ['2018-12-01T12:30:00Z', { date: '2018-12-01', minutes: 10 * 60 + 30 }] // horário de verão (UTC-2)
  ])('%s', (instant, expected) => {
    expect(toWallClock(instant)).toEqual(expected)
  })

  it('aceita milissegundos', () => {
    expect(toWallClock(Date.parse('2026-10-17T17:00:00Z'))).toEqual({ date: '2026-10-17', minutes: 840 })
  })
})

describe('fromWallClock', () => {
  it.each([
    ['2026-10-17', 14 * 60, '2026-10-17T17:00:00Z'],
    ['2026-10-17', 0, '2026-10-17T03:00:00Z'],
    ['2026-10-17', 23 * 60 + 45, '2026-10-18T02:45:00Z'],
    ['2026-10-17', 24 * 60, '2026-10-18T03:00:00Z'],
    ['2018-12-01', 10 * 60 + 30, '2018-12-01T12:30:00Z'], // horário de verão (UTC-2)
    ['2018-11-04', 90, '2018-11-04T03:30:00Z'] // primeiro dia do horário de verão
  ])('%s %i min → %s', (date, minutes, expected) => {
    expect(fromWallClock(date, minutes)).toBe(expected)
  })

  it('é o inverso de toWallClock', () => {
    const w = toWallClock('2026-03-05T11:15:00Z')
    expect(fromWallClock(w.date, w.minutes)).toBe('2026-03-05T11:15:00Z')
  })
})

describe('isDateOnly', () => {
  it.each([
    ['2026-10-17', true], ['2024-02-29', true], ['2026-02-29', false], ['2026-13-01', false],
    ['2026-1-01', false], ['17/10/2026', false], ['', false], ['x2026-10-17', false], ['2026-10-17x', false]
  ])('%s → %s', (value, expected) => {
    expect(isDateOnly(value)).toBe(expected)
  })
})

describe('addDays e startOfWeek', () => {
  it.each([
    ['2026-10-17', 1, '2026-10-18'], ['2026-10-31', 1, '2026-11-01'], ['2026-01-01', -1, '2025-12-31'],
    ['2026-10-17', 0, '2026-10-17'], ['2026-10-17', 7, '2026-10-24']
  ])('addDays(%s, %i) → %s', (date, days, expected) => {
    expect(addDays(date, days)).toBe(expected)
  })

  it.each([
    ['2026-10-12', '2026-10-12'], // segunda
    ['2026-10-17', '2026-10-12'], // sábado
    ['2026-10-18', '2026-10-12'], // domingo
    ['2026-10-13', '2026-10-12'] // terça
  ])('startOfWeek(%s) → %s', (date, expected) => {
    expect(startOfWeek(date)).toBe(expected)
  })
})

describe('minutesToTime e timeToMinutes', () => {
  it.each([[0, '00:00'], [570, '09:30'], [1439, '23:59'], [65, '01:05']])('%i → %s', (m, t) => {
    expect(minutesToTime(m)).toBe(t)
    expect(timeToMinutes(t)).toBe(m)
  })

  it.each(['', '9:30', '24:00', '12:60', '12:5', 'ab:cd', '12:30:00', 'x12:30'])('%s → null', (t) => {
    expect(timeToMinutes(t)).toBeNull()
  })

  it.each([['19:59', 1199], ['20:00', 1200], ['23:00', 1380]])('%s → %i', (t, m) => {
    expect(timeToMinutes(t)).toBe(m)
  })
})

describe('parseAgendaQuery e agendaRouteQuery', () => {
  const today = '2026-10-17'

  it('sem query usa os padrões', () => {
    expect(parseAgendaQuery({}, today)).toEqual({ view: 'week', date: today, roomId: '', dentistId: '' })
  })

  it('lê visão, dia e filtros', () => {
    expect(parseAgendaQuery({ view: 'day', date: '2026-10-20', room: 'r1', dentist: 'd1' }, today))
      .toEqual({ view: 'day', date: '2026-10-20', roomId: 'r1', dentistId: 'd1' })
  })

  it('valor inválido vira o padrão; lista usa o primeiro', () => {
    expect(parseAgendaQuery({ view: 'month', date: '2026-02-30', room: ['r2', 'r3'] }, today))
      .toEqual({ view: 'week', date: today, roomId: 'r2', dentistId: '' })
  })

  it('omite os padrões', () => {
    expect(agendaRouteQuery({ view: 'week', date: today, roomId: '', dentistId: '' }, today)).toEqual({})
  })

  it('ida e volta', () => {
    const q = { view: 'day' as const, date: '2026-10-20', roomId: 'r1', dentistId: 'd1' }
    const route = agendaRouteQuery(q, today)
    expect(route).toEqual({ view: 'day', date: '2026-10-20', room: 'r1', dentist: 'd1' })
    expect(parseAgendaQuery(route, today)).toEqual(q)
  })
})

describe('agendaDays, agendaRange e shiftAgenda', () => {
  it('semana: segunda a domingo', () => {
    expect(agendaDays({ view: 'week', date: '2026-10-17' })).toEqual([
      '2026-10-12', '2026-10-13', '2026-10-14', '2026-10-15', '2026-10-16', '2026-10-17', '2026-10-18'
    ])
  })

  it('dia: só o dia', () => {
    expect(agendaDays({ view: 'day', date: '2026-10-17' })).toEqual(['2026-10-17'])
  })

  it('período da semana e do dia em UTC', () => {
    expect(agendaRange({ view: 'week', date: '2026-10-17' }))
      .toEqual({ from: '2026-10-12T03:00:00Z', to: '2026-10-19T03:00:00Z' })
    expect(agendaRange({ view: 'day', date: '2026-10-17' }))
      .toEqual({ from: '2026-10-17T03:00:00Z', to: '2026-10-18T03:00:00Z' })
  })

  it.each([
    ['week', 1, '2026-10-24'], ['week', -1, '2026-10-10'], ['day', 1, '2026-10-18'], ['day', -1, '2026-10-16']
  ] as const)('%s %i → %s', (view, step, expected) => {
    expect(shiftAgenda({ view, date: '2026-10-17' }, step)).toBe(expected)
  })
})

describe('agendaTitle e dayColumnLabel', () => {
  it('dia por extenso', () => {
    expect(agendaTitle({ view: 'day', date: '2026-10-17' })).toBe('sábado, 17 de outubro de 2026')
  })

  it.each([
    ['2026-10-17', '12 – 18 de out. de 2026'],
    ['2026-10-01', '28 de set. – 4 de out. de 2026'],
    ['2026-01-01', '29 de dez. de 2025 – 4 de jan. de 2026']
  ])('semana de %s → %s', (date, title) => {
    expect(agendaTitle({ view: 'week', date })).toBe(title)
  })

  it('só espaços comuns', () => {
    for (const date of ['2026-10-17', '2026-10-01', '2026-01-01']) {
      expect(agendaTitle({ view: 'week', date })).not.toMatch(/[^\S ]/)
      expect(agendaTitle({ view: 'day', date })).not.toMatch(/[^\S ]/)
      expect(dayColumnLabel(date)).not.toMatch(/[^\S ]/)
    }
  })

  it.each([['2026-10-12', 'seg. 12'], ['2026-10-18', 'dom. 18'], ['2026-10-05', 'seg. 5']])('%s → %s', (date, label) => {
    expect(dayColumnLabel(date)).toBe(label)
  })
})

describe('toBlock', () => {
  it('dia e minutos no fuso da clínica', () => {
    expect(toBlock(appt)).toMatchObject({ appointment: appt, date: '2026-10-17', start: 840, end: 885 })
  })

  it('consulta que passa da meia-noite é cortada no fim do dia', () => {
    const late = { ...appt, starts_at: '2026-10-18T02:00:00Z', ends_at: '2026-10-18T04:00:00Z' }
    expect(toBlock(late)).toMatchObject({ date: '2026-10-17', start: 23 * 60, end: 24 * 60 })
  })
})

describe('gridHours', () => {
  it('sem consultas: o padrão', () => {
    expect(gridHours([])).toEqual({ start: 7, end: 21 })
  })

  it('dentro do padrão não muda', () => {
    expect(gridHours([{ start: 7 * 60, end: 21 * 60 }])).toEqual({ start: 7, end: 21 })
  })

  it('amplia para caber consultas fora do horário', () => {
    expect(gridHours([{ start: 6 * 60 + 30, end: 7 * 60 }, { start: 20 * 60, end: 21 * 60 + 15 }]))
      .toEqual({ start: 6, end: 22 })
  })
})

describe('overlapLayout', () => {
  it('sem sobreposição: cada um sozinho', () => {
    const out = overlapLayout([{ id: 'a', start: 0, end: 30 }, { id: 'b', start: 30, end: 60 }])
    expect(out.get('a')).toEqual({ index: 0, total: 1 })
    expect(out.get('b')).toEqual({ index: 0, total: 1 })
  })

  it('sobreposição transitiva forma um grupo, pela ordem de início', () => {
    const out = overlapLayout([
      { id: 'c', start: 50, end: 80 },
      { id: 'a', start: 0, end: 60 },
      { id: 'b', start: 10, end: 20 },
      { id: 'd', start: 90, end: 100 }
    ])
    expect(out.get('a')).toEqual({ index: 0, total: 3 })
    expect(out.get('b')).toEqual({ index: 1, total: 3 })
    expect(out.get('c')).toEqual({ index: 2, total: 3 })
    expect(out.get('d')).toEqual({ index: 0, total: 1 })
    expect(out.size).toBe(4)
  })

  it('mesmo início: o mais curto primeiro', () => {
    const out = overlapLayout([{ id: 'long', start: 0, end: 60 }, { id: 'short', start: 0, end: 15 }])
    expect(out.get('short')).toEqual({ index: 0, total: 2 })
    expect(out.get('long')).toEqual({ index: 1, total: 2 })
  })

  it('o fim do grupo é o maior fim, não o último', () => {
    const out = overlapLayout([
      { id: 'a', start: 0, end: 100 }, { id: 'b', start: 10, end: 20 }, { id: 'c', start: 50, end: 60 }
    ])
    expect(out.get('c')).toEqual({ index: 2, total: 3 })
  })

  it('não altera a lista recebida', () => {
    const items = [{ id: 'b', start: 30, end: 60 }, { id: 'a', start: 0, end: 30 }]
    overlapLayout(items)
    expect(items.map(i => i.id)).toEqual(['b', 'a'])
  })
})

describe('arraste', () => {
  it.each([[0, 0], [7, 0], [8, 15], [22, 15], [23, 30], [-8, -15]])('snapToSlot(%i) → %i', (m, expected) => {
    expect(snapToSlot(m)).toBe(expected)
  })

  const block = { start: 600, end: 660 } // 10:00–11:00

  it.each([
    [0, 600], [20, 615], [-31, 570], [-1000, 420], [1000, 1200]
  ])('movedStart delta %i → %i (grade 07–21)', (delta, expected) => {
    expect(movedStart(block, delta, 420, 1260)).toBe(expected)
  })

  it.each([
    [0, 660], [10, 675], [-50, 615], [-1000, 615], [1000, 1260]
  ])('resizedEnd delta %i → %i', (delta, expected) => {
    expect(resizedEnd(block, delta, 1260)).toBe(expected)
  })

  it.each([
    [600, 600, { start: 600, end: 600 + DEFAULT_DURATION }],
    [607, 614, { start: 600, end: 630 }], // mesmo slot: clique
    [600, 650, { start: 600, end: 660 }],
    [650, 600, { start: 600, end: 660 }], // para cima
    [1250, 1250, { start: 1245, end: 1260 }], // clique no fim da grade
    [1200, 1259, { start: 1200, end: 1260 }]
  ])('createRange(%i, %i)', (anchor, current, expected) => {
    expect(createRange(anchor, current, 1260)).toEqual(expected)
  })
})

describe('cores', () => {
  it.each([[0, DENTIST_COLORS[0]], [1, DENTIST_COLORS[1]], [8, DENTIST_COLORS[0]], [-1, NEUTRAL_COLOR]])('dentistColor(%i)', (i, c) => {
    expect(dentistColor(i)).toBe(c)
  })

  it('tinta com alfa 0,12 e trilho na cor', () => {
    expect(blockColorStyle('#3B82F6')).toEqual({
      backgroundImage: 'linear-gradient(rgba(59, 130, 246, 0.12), rgba(59, 130, 246, 0.12))',
      borderLeftColor: '#3B82F6'
    })
  })

  it.each(['', 'red', '#FFF', '#12345G', 'x#123456', '#1234567'])('cor inválida %s vira neutra', (hex) => {
    expect(blockColorStyle(hex).borderLeftColor).toBe(NEUTRAL_COLOR)
  })
})

describe('formulário', () => {
  it('newAppointmentForm usa os horários e filtros', () => {
    expect(newAppointmentForm({ date: '2026-10-17', start: 600, end: 630, roomId: 'r1', dentistId: 'd1' })).toEqual({
      patientId: '', date: '2026-10-17', start: '10:00', end: '10:30', roomId: 'r1', dentistId: 'd1', reason: ''
    })
  })

  it('newAppointmentForm sem filtros e com fim à meia-noite', () => {
    expect(newAppointmentForm({ date: '2026-10-17', start: 1425, end: 1440 })).toMatchObject({
      end: '23:59', roomId: '', dentistId: ''
    })
  })

  it('appointmentToForm no fuso da clínica', () => {
    expect(appointmentToForm(appt)).toEqual({ ...validForm, reason: 'Limpeza' })
    expect(appointmentToForm({ ...appt, reason: null }).reason).toBe('')
  })

  it('formulário válido não tem erros', () => {
    expect(appointmentFormErrors(validForm)).toEqual({})
  })

  it('campos vazios', () => {
    expect(appointmentFormErrors({
      patientId: '', date: '', start: '', end: '', roomId: '', dentistId: '', reason: ''
    })).toEqual({
      patient_id: 'Escolha o paciente', date: 'Data inválida', starts_at: 'Horário inválido',
      ends_at: 'Horário inválido', room_id: 'Escolha a sala', dentist_id: 'Escolha o dentista'
    })
  })

  it.each([['14:00', '14:00'], ['14:00', '13:45']])('fim %s antes ou igual ao início %s', (start, end) => {
    expect(appointmentFormErrors({ ...validForm, start, end })).toEqual({ ends_at: 'Deve ser depois do início' })
  })

  it.each(['14:45', '00:00'])('início inválido não compara o fim %s', (end) => {
    expect(appointmentFormErrors({ ...validForm, start: 'x', end })).toEqual({ starts_at: 'Horário inválido' })
  })

  it('motivo: até 500 caracteres, sem contar espaços das pontas', () => {
    expect(appointmentFormErrors({ ...validForm, reason: ` ${'a'.repeat(500)} ` })).toEqual({})
    expect(appointmentFormErrors({ ...validForm, reason: 'a'.repeat(501) })).toEqual({ reason: 'Máximo de 500 caracteres' })
  })

  it('formToSchedule e formToAppointmentInput', () => {
    const schedule = {
      dentist_id: 'd1', room_id: 'r1', starts_at: '2026-10-17T17:00:00Z', ends_at: '2026-10-17T17:45:00Z', reason: null
    }
    expect(formToSchedule({ ...validForm, reason: '   ' })).toEqual(schedule)
    expect(formToSchedule({ ...validForm, reason: ' Dor ' }).reason).toBe('Dor')
    expect(formToAppointmentInput(validForm)).toEqual({ patient_id: 'p1', ...schedule })
  })

  it('rescheduled mantém sala e motivo; troca o dentista só se pedido', () => {
    expect(rescheduled(appt, { date: '2026-10-18', start: 540, end: 600 })).toEqual({
      dentist_id: 'd1', room_id: 'r1', starts_at: '2026-10-18T12:00:00Z', ends_at: '2026-10-18T13:00:00Z', reason: 'Limpeza'
    })
    expect(rescheduled(appt, { date: '2026-10-17', start: 840, end: 885, dentistId: 'd2' }).dentist_id).toBe('d2')
  })
})

describe('conflito de horário', () => {
  it('lê a consulta conflitante do 409', () => {
    const err = new ApiError(409, 'schedule_conflict', 'A sala já tem consulta neste horário', {}, { conflict: appt })
    expect(scheduleConflict(err)).toBe(appt)
  })

  it.each([
    ['outro código', new ApiError(409, 'conflict', 'Alterada', {}, { conflict: appt })],
    ['sem a consulta', new ApiError(409, 'schedule_conflict', 'x')],
    ['não é ApiError', new Error('x')],
    ['nulo', null]
  ])('%s → null', (_, err) => {
    expect(scheduleConflict(err)).toBeNull()
  })

  it('resumo com paciente, horário, sala e dentista', () => {
    expect(conflictSummary(appt)).toBe('Maria Silva · 17/10/2026 14:00–14:45 · Sala 1 · Dra. Ana')
  })
})

describe('nextSteps', () => {
  it.each<[AppointmentStatus, AppointmentStatus[]]>([
    ['scheduled', ['confirmed', 'checked_in', 'no_show']],
    ['confirmed', ['checked_in', 'no_show']],
    ['checked_in', ['in_treatment']],
    ['in_treatment', ['completed']],
    ['completed', []], ['cancelled', []], ['no_show', []]
  ])('%s → %j', (status, expected) => {
    expect(nextSteps(status)).toEqual(expected)
  })

  it('todo passo tem rótulo e nenhum leva ao cancelamento', () => {
    const all: AppointmentStatus[] = ['scheduled', 'confirmed', 'checked_in', 'in_treatment', 'completed', 'cancelled', 'no_show']
    for (const status of all) {
      for (const step of nextSteps(status)) {
        expect(STEP_LABEL[step]).toBeTruthy()
        expect(step).not.toBe('cancelled')
      }
    }
  })

  it('só consulta que não é final tem próximo passo', () => {
    for (const s of ['scheduled', 'confirmed', 'checked_in', 'in_treatment'] as const) {
      expect(isFinalStatus(s)).toBe(false)
      expect(nextSteps(s).length).toBeGreaterThan(0)
    }
  })
})

describe('signatureState', () => {
  it.each([
    ['completed', true, 'signed'],
    ['completed', false, 'unsigned'],
    ['in_treatment', false, null],
    ['in_treatment', true, null],
    ['cancelled', false, null],
    ['no_show', false, null],
    ['scheduled', false, null]
  ] as const)('%s, signed=%s → %s', (status, signed, expected) => {
    expect(signatureState({ status, signed })).toBe(expected)
  })
})

describe('dataUrlToBase64', () => {
  it('tira só o prefixo data: do PNG', () => {
    expect(dataUrlToBase64('data:image/png;base64,iVBORw0KGgo=')).toBe('iVBORw0KGgo=')
  })

  it('não mexe no que não tem o prefixo', () => {
    expect(dataUrlToBase64('iVBORw0KGgo=')).toBe('iVBORw0KGgo=')
    expect(dataUrlToBase64('data:image/jpeg;base64,abc')).toBe('data:image/jpeg;base64,abc')
  })
})

describe('appointmentIdFromQuery', () => {
  it.each<[Record<string, string | null | (string | null)[] | undefined>, string | null]>([
    [{}, null],
    [{ appointment: '' }, null],
    [{ appointment: null }, null],
    [{ appointment: 'a1' }, 'a1'],
    [{ appointment: ['a2', 'a3'] }, 'a2'],
    [{ tab: 'odontogram' }, null]
  ])('%j → %s', (query, expected) => {
    expect(appointmentIdFromQuery(query)).toBe(expected)
  })
})

describe('appointmentAgendaPath', () => {
  it('abre a consulta na agenda', () => {
    expect(appointmentAgendaPath('a1')).toBe('/agenda?appointment=a1')
  })

  it('codifica o id', () => {
    expect(appointmentAgendaPath('a b&c')).toBe('/agenda?appointment=a%20b%26c')
  })
})

describe('patientTabQuery', () => {
  it('Resumo tira só a aba e mantém a consulta de origem', () => {
    expect(patientTabQuery({ tab: 'odontogram', appointment: 'a1' }, 'summary')).toEqual({ appointment: 'a1' })
  })

  it('outra aba mantém a consulta de origem', () => {
    expect(patientTabQuery({ appointment: 'a1' }, 'odontogram')).toEqual({ appointment: 'a1', tab: 'odontogram' })
    expect(patientTabQuery({ tab: 'odontogram', appointment: 'a1' }, 'documents'))
      .toEqual({ appointment: 'a1', tab: 'documents' })
  })

  it('Resumo → Odontograma volta com a consulta', () => {
    const summary = patientTabQuery({ tab: 'odontogram', appointment: 'a1' }, 'summary')
    expect(patientTabQuery(summary, 'odontogram')).toEqual({ appointment: 'a1', tab: 'odontogram' })
  })

  it('sem consulta: Resumo deixa a query vazia', () => {
    expect(patientTabQuery({ tab: 'documents' }, 'summary')).toEqual({})
  })

  it('não altera a query recebida', () => {
    const query = { tab: 'odontogram', appointment: 'a1' }
    patientTabQuery(query, 'summary')
    expect(query).toEqual({ tab: 'odontogram', appointment: 'a1' })
  })
})

describe('agendaQueryShowing', () => {
  // 2026-10-17 é sábado; a semana vai de 12 a 18/10.
  const week = { view: 'week' as const, date: '2026-10-14', roomId: 'r1', dentistId: 'd1' }

  it('consulta na semana exibida: nada muda', () => {
    expect(agendaQueryShowing(week, appt.starts_at)).toBe(week)
  })

  it('consulta fora da semana: vai para o dia dela e mantém visão e filtros', () => {
    expect(agendaQueryShowing(week, '2026-10-21T13:00:00Z'))
      .toEqual({ view: 'week', date: '2026-10-21', roomId: 'r1', dentistId: 'd1' })
  })

  it('visão diária: outro dia muda a data', () => {
    const day = { ...week, view: 'day' as const, date: '2026-10-16' }
    expect(agendaQueryShowing(day, appt.starts_at)).toEqual({ ...day, date: '2026-10-17' })
    expect(agendaQueryShowing({ ...day, date: '2026-10-17' }, appt.starts_at)).toEqual({ ...day, date: '2026-10-17' })
  })

  it('usa o dia no fuso da clínica (22h em São Paulo é o dia seguinte em UTC)', () => {
    const day = { ...week, view: 'day' as const, date: '2026-10-17' }
    expect(agendaQueryShowing(day, '2026-10-18T01:00:00Z')).toBe(day)
  })
})
