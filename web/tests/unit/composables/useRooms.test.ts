import { describe, expect, it } from 'vitest'
import { emptyRoomForm, formToRoomInput, ROOM_COLORS } from '~/composables/useRooms'
import type { Room } from '~/types/api'

const room: Room = {
  id: 'r1', name: 'Sala 1', color: '#10b981', position: 3,
  created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z'
}

describe('useRooms', () => {
  it('formulário vazio usa a primeira cor da paleta', () => {
    expect(emptyRoomForm()).toEqual({ name: '', color: ROOM_COLORS[0] })
  })

  it('paleta em hex minúsculo, como a API devolve', () => {
    for (const c of ROOM_COLORS) expect(c).toMatch(/^#[0-9a-f]{6}$/)
  })

  it('cadastro apara o nome e não envia posição', () => {
    expect(formToRoomInput({ name: '  Sala 2 ', color: '#3b82f6' })).toEqual({ name: 'Sala 2', color: '#3b82f6' })
    expect(formToRoomInput({ name: 'X', color: '#3b82f6' }, null)).not.toHaveProperty('position')
  })

  it('edição mantém a posição da sala', () => {
    expect(formToRoomInput({ name: 'Sala 1', color: '#ef4444' }, room))
      .toEqual({ name: 'Sala 1', color: '#ef4444', position: 3 })
  })

  it('posição 0 também é enviada', () => {
    expect(formToRoomInput({ name: 'A', color: '#ef4444' }, { ...room, position: 0 }).position).toBe(0)
  })
})
