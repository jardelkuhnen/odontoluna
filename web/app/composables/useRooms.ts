import type { ApiResponse, Room, RoomInput } from '~/types/api'

/** Paleta das salas (cores de identificação na agenda). */
export const ROOM_COLORS = [
  '#3b82f6', '#10b981', '#f59e0b', '#ef4444',
  '#8b5cf6', '#ec4899', '#06b6d4', '#f97316'
] as const

export interface RoomForm {
  name: string
  color: string
}

export function emptyRoomForm(): RoomForm {
  return { name: '', color: ROOM_COLORS[0] }
}

/**
 * Corpo da API. Na edição a posição atual é mantida (o PUT a exige); no
 * cadastro fica de fora e a sala vai para o fim da lista.
 */
export function formToRoomInput(form: RoomForm, room?: Room | null): RoomInput {
  const input: RoomInput = { name: form.name.trim(), color: form.color }
  if (room) input.position = room.position
  return input
}

// --- API ----------------------------------------------------------------

/** Salas da clínica (`/rooms`): leitura para todos, escrita só admin. */
export function useRooms() {
  const { get, post, put, del } = useApi()

  return {
    list: async () => (await get<ApiResponse<Room[]>>('/rooms')).data,
    create: async (input: RoomInput) => (await post<ApiResponse<Room>>('/rooms', input)).data,
    update: async (id: string, input: RoomInput) =>
      (await put<ApiResponse<Room>>(`/rooms/${id}`, input)).data,
    /** Arquiva: a sala sai da lista e não recebe novas consultas. */
    archive: async (id: string) => {
      await del(`/rooms/${id}`)
    }
  }
}
