import type { ApiResponse, AssistantSettings, SelfServiceSettings } from '~/types/api'
import {
  ASSISTANT_SETTINGS_PATH,
  SELF_SERVICE_PATH,
  noticePayload,
  type AssistantProvider
} from '~/utils/attendanceSettings'

/** Prazo em /clinic/self-service e provedor em /clinic/assistant. Sem chave. */
export function useAttendanceSettings() {
  const { get, put } = useApi()
  return {
    getNotice: async () => (await get<ApiResponse<SelfServiceSettings>>(SELF_SERVICE_PATH)).data,
    updateNotice: async (minutes: number) =>
      (await put<ApiResponse<SelfServiceSettings>>(SELF_SERVICE_PATH, noticePayload(minutes))).data,
    getAssistant: async () => (await get<ApiResponse<AssistantSettings>>(ASSISTANT_SETTINGS_PATH)).data,
    updateAssistant: async (body: { provider: AssistantProvider, model: string }) =>
      (await put<ApiResponse<AssistantSettings>>(ASSISTANT_SETTINGS_PATH, body)).data
  }
}
