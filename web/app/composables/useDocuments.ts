import type {
  ApiList, ApiResponse, DocumentCategory, DocumentDownload, DocumentUpload, PatientDocument, Role
} from '~/types/api'

/** Limite por arquivo (espelha `MaxSizeBytes` da API). */
export const DOCUMENT_MAX_BYTES = 15 * 1024 * 1024

/** Documentos por página da lista da ficha. */
export const DOCUMENT_PAGE_SIZE = 20

/** Papéis que excluem documentos; a recepção não (AGENTS.md §7). */
export const DOCUMENT_DELETE_ROLES: Role[] = ['admin', 'dentist']

export const CATEGORY_LABEL: Record<DocumentCategory, string> = {
  clinical: 'Clínico',
  administrative: 'Administrativo'
}

/** Tipos aceitos pela API, pela extensão quando o navegador não informa o tipo (ex.: HEIC). */
const TYPE_BY_EXTENSION: Record<string, string> = {
  pdf: 'application/pdf',
  jpg: 'image/jpeg',
  jpeg: 'image/jpeg',
  png: 'image/png',
  heic: 'image/heic'
}
const ACCEPTED_TYPES = new Set(Object.values(TYPE_BY_EXTENSION))

/** Valor do `accept` do seletor de arquivo. */
export const DOCUMENT_ACCEPT = '.pdf,.jpg,.jpeg,.png,.heic'

/** Categorias que o papel enxerga e envia: recepção só as administrativas (AGENTS.md §7). */
export function categoriesForRole(role: Role | undefined): DocumentCategory[] {
  if (role === 'admin' || role === 'dentist') return ['clinical', 'administrative']
  if (role === 'reception') return ['administrative']
  return []
}

/** Content-Type a declarar na API: o do navegador, ou o da extensão; null se não é aceito. */
export function documentContentType(file: { name: string, type: string }): string | null {
  if (ACCEPTED_TYPES.has(file.type)) return file.type
  if (file.type) return null
  const ext = file.name.split('.').pop()?.toLowerCase() ?? ''
  return TYPE_BY_EXTENSION[ext] ?? null
}

/** Tamanho legível em pt-BR: `850 KB`, `2,5 MB`. */
export function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  const kb = bytes / 1024
  if (kb < 1024) return `${Math.round(kb)} KB`
  return `${(kb / 1024).toFixed(1).replace('.', ',')} MB`
}

/** Erro a mostrar antes de enviar, ou null se o arquivo pode ir. */
export function documentFileError(file: { name: string, type: string, size: number }): string | null {
  if (file.size === 0) return 'O arquivo está vazio'
  if (file.size > DOCUMENT_MAX_BYTES) return 'O arquivo passa de 15 MB'
  if (!documentContentType(file)) return 'Tipo não aceito. Envie PDF, JPG, PNG ou HEIC'
  return null
}

/** PUT do arquivo na URL pré-assinada, com progresso (0–100). Sem token da API: a URL já autoriza. */
export function putToStorage(
  url: string, file: File, contentType: string, onProgress: (percent: number) => void
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', url)
    xhr.setRequestHeader('Content-Type', contentType)
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress(Math.round((e.loaded / e.total) * 100))
    }
    xhr.onload = () => (xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new Error(`storage ${xhr.status}`)))
    xhr.onerror = () => reject(new Error('storage network'))
    xhr.send(file)
  })
}

/** Documentos do paciente: URL pré-assinada de envio, confirmação, download e exclusão. */
export function useDocuments() {
  const { get, post, del } = useApi()

  return {
    list: async (patientId: string, page = 1) =>
      await get<ApiList<PatientDocument>>(`/patients/${patientId}/documents`, {
        query: { page, page_size: DOCUMENT_PAGE_SIZE }
      }),
    /** Envio em três passos: pede a URL, envia o arquivo ao storage e confirma. */
    upload: async (
      patientId: string, file: File, category: DocumentCategory, onProgress: (percent: number) => void
    ) => {
      const contentType = documentContentType(file)
      if (!contentType) throw new Error('Tipo de arquivo não aceito')
      const created = (await post<ApiResponse<DocumentUpload>>(`/patients/${patientId}/documents`, {
        category, name: file.name, content_type: contentType, size_bytes: file.size
      })).data
      await putToStorage(created.upload_url, file, contentType, onProgress)
      return (await post<ApiResponse<PatientDocument>>(`/documents/${created.id}/confirm`)).data
    },
    /** URL assinada de curta duração: `inline` para exibir no navegador, `attachment` para baixar. */
    downloadUrl: async (id: string, disposition: 'inline' | 'attachment' = 'attachment') =>
      (await get<ApiResponse<DocumentDownload>>(`/documents/${id}/download`, {
        query: { disposition }
      })).data.url,
    remove: async (id: string) => {
      await del(`/documents/${id}`)
    }
  }
}
