import { describe, expect, it } from 'vitest'
import {
  dentistConflicts, durationMinutes, lastVisitLabel, maintenanceStatusLabel, maintenanceSummary, maintenanceWindow,
  nextFreeStart, splitWallClock
} from '~/composables/useNextMaintenance'
import type { Appointment, ClinicHour, PlanMaintenance } from '~/types/api'

function appt(patch: Partial<Appointment>): Appointment {
  return {
    id: 'a1', patient_id: 'p1', patient_name: 'Maria', dentist_id: 'd1', dentist_name: 'Dra. Ana',
    room_id: 'r1', room_name: 'Sala 1', starts_at: '2030-04-01T12:00:00Z', ends_at: '2030-04-01T12:30:00Z',
    status: 'scheduled', status_changed_at: '2030-01-01T00:00:00Z', reason: null, cancellation_reason: null,
    treatment_plan_id: null, maintenance: false, created_at: '2030-01-01T00:00:00Z', updated_at: '2030-01-01T00:00:00Z',
    ...patch
  }
}

describe('splitWallClock', () => {
  it('reads the clinic wall clock, not UTC', () => {
    expect(splitWallClock('2030-04-01T12:00:00Z')).toEqual({ date: '2030-04-01', time: '09:00' })
    // 01:30 UTC ainda é o dia anterior em São Paulo
    expect(splitWallClock('2030-04-02T01:30:00Z')).toEqual({ date: '2030-04-01', time: '22:30' })
  })
})

describe('maintenanceWindow', () => {
  it('turns wall clock into UTC instants keeping the duration', () => {
    expect(maintenanceWindow('2030-04-01', '09:00', 30)).toEqual({
      starts_at: '2030-04-01T12:00:00Z', ends_at: '2030-04-01T12:30:00Z'
    })
    expect(maintenanceWindow('2030-04-01', '23:30', 90)).toEqual({
      starts_at: '2030-04-02T02:30:00Z', ends_at: '2030-04-02T04:00:00Z'
    })
  })

  it.each([
    ['empty date', '', '09:00'],
    ['malformed date', '01/04/2030', '09:00'],
    ['impossible date', '2030-02-30', '09:00'],
    ['empty time', '2030-04-01', ''],
    ['invalid time', '2030-04-01', '25:00']
  ])('rejects %s', (_name, date, time) => {
    expect(maintenanceWindow(date, time, 30)).toBeNull()
  })
})

describe('durationMinutes', () => {
  it('is the length of the slot in minutes', () => {
    expect(durationMinutes({ starts_at: '2030-04-01T12:00:00Z', ends_at: '2030-04-01T12:45:00Z' })).toBe(45)
  })
})

describe('dentistConflicts', () => {
  const start = '2030-04-01T12:00:00Z'
  const end = '2030-04-01T12:30:00Z'

  it('finds overlapping appointments of the same dentist', () => {
    const list = [appt({ id: 'x', starts_at: '2030-04-01T12:15:00Z', ends_at: '2030-04-01T12:45:00Z' })]
    expect(dentistConflicts(list, 'd1', start, end, 'self').map(a => a.id)).toEqual(['x'])
  })

  it('ignores touching, other dentists, cancelled and the appointment being completed', () => {
    const list = [
      appt({ id: 'before', starts_at: '2030-04-01T11:30:00Z', ends_at: start }),
      appt({ id: 'after', starts_at: end, ends_at: '2030-04-01T13:00:00Z' }),
      appt({ id: 'other', dentist_id: 'd2' }),
      appt({ id: 'cancelled', status: 'cancelled' }),
      appt({ id: 'self' })
    ]
    expect(dentistConflicts(list, 'd1', start, end, 'self')).toEqual([])
  })

  it('counts no-show as occupying the slot only when not cancelled', () => {
    expect(dentistConflicts([appt({ id: 'ns', status: 'no_show' })], 'd1', start, end, 'self')).toHaveLength(1)
  })
})

describe('nextFreeStart', () => {
  // 2030-04-01 é segunda-feira; 09:00 em São Paulo = 12:00Z
  const date = '2030-04-01'
  const at = (hhmm: string, id = 'x') => {
    const [h, m] = hhmm.split(':').map(Number)
    const startsAt = new Date(Date.UTC(2030, 3, 1, h! + 3, m!)).toISOString().replace('.000Z', 'Z')
    return appt({ id, starts_at: startsAt, ends_at: new Date(Date.parse(startsAt) + 30 * 60_000).toISOString().replace('.000Z', 'Z') })
  }
  const open: ClinicHour[] = [
    { weekday: 1, opens_at: '08:00', closes_at: '12:00' },
    { weekday: 1, opens_at: '13:00', closes_at: '18:00' }
  ]

  it('returns the given time when the dentist is free', () => {
    expect(nextFreeStart([], open, date, 540, 30, 'd1', 'self')).toBe('09:00')
  })

  it('moves to the end of the busy slot, same duration', () => {
    expect(nextFreeStart([at('09:00')], open, date, 540, 30, 'd1', 'self')).toBe('09:30')
    expect(nextFreeStart([at('09:00'), at('09:30')], open, date, 540, 30, 'd1', 'self')).toBe('10:00')
  })

  it('needs room for the whole duration', () => {
    // a partir de 09:30, 60 min não cabem antes da consulta das 10:00 (até 10:30)
    expect(nextFreeStart([at('10:00')], open, date, 570, 60, 'd1', 'self')).toBe('10:30')
  })

  it('stays inside business hours, skipping the lunch break', () => {
    const list = [at('11:00'), at('11:30')]
    expect(nextFreeStart(list, open, date, 660, 30, 'd1', 'self')).toBe('13:00')
  })

  it('ignores other dentists and the appointment being completed', () => {
    const list = [appt({ ...at('09:00'), dentist_id: 'd2' }), at('09:00', 'self')]
    expect(nextFreeStart(list, open, date, 540, 30, 'd1', 'self')).toBe('09:00')
  })

  it('returns null when the rest of the day has no room', () => {
    const list = [at('17:00'), at('17:30')]
    expect(nextFreeStart(list, open, date, 1020, 30, 'd1', 'self')).toBeNull()
    expect(nextFreeStart([], open, date, 1050, 60, 'd1', 'self')).toBeNull()
  })

  it('uses the whole day when the clinic has no hours', () => {
    expect(nextFreeStart([at('09:00')], [], date, 540, 30, 'd1', 'self')).toBe('09:30')
    expect(nextFreeStart([], [], date, 23 * 60 + 30, 30, 'd1', 'self')).toBe('23:30')
    expect(nextFreeStart([], [], date, 23 * 60 + 45, 30, 'd1', 'self')).toBeNull()
  })
})

describe('labels', () => {
  const m: PlanMaintenance = {
    id: 'm1', starts_at: '2030-04-01T12:00:00Z', ends_at: '2030-04-01T12:30:00Z', status: 'scheduled',
    dentist_id: 'd1', dentist_name: 'Dra. Ana', room_id: 'r1', room_name: 'Sala 1'
  }

  it('summarises date, time and dentist', () => {
    expect(maintenanceSummary(m)).toMatch(/^01\/04\/2030.*09:00 · Dra\. Ana$/)
  })

  it('names the maintenance status', () => {
    expect(maintenanceStatusLabel(m)).toBe('Agendada')
    expect(maintenanceStatusLabel({ ...m, status: 'confirmed' })).toBe('Confirmada')
  })

  it('shows the last visit or says there is none', () => {
    expect(lastVisitLabel('2030-03-04T12:00:00Z')).toMatch(/^Última visita em 04\/03\/2030$/)
    expect(lastVisitLabel(null)).toBe('Nenhuma visita registrada')
  })
})
