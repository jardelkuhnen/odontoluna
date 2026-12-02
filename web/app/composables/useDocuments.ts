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
  administrative: 'Administrativo',
  visit_term: 'Termo de atendimento',
  issued: 'Emitido'
}

/** Cor do selo da categoria na lista. */
export const CATEGORY_COLOR: Record<DocumentCategory, 'primary' | 'success' | 'neutral'> = {
  clinical: 'primary',
  administrative: 'neutral',
  visit_term: 'success',
  issued: 'primary'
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

/**
 * Categorias que o papel envia: recepção só as administrativas (AGENTS.md §7).
 * O termo de atendimento é gerado pela API ao concluir a consulta e não se envia.
 */
export function categoriesForRole(role: Role | undefined): DocumentCategory[] {
  if (role === 'admin' || role === 'dentist') return ['clinical', 'administrative']
  if (role === 'reception') return ['administrative']
  return []
}

/**
 * Categorias que o papel enxerga (filtro da lista): as que envia, o termo de
 * atendimento e, só para admin e dentista, os documentos emitidos (receita).
 */
export function visibleCategoriesForRole(role: Role | undefined): DocumentCategory[] {
  const sendable = categoriesForRole(role)
  if (!sendable.length) return []
  return role === 'reception' ? [...sendable, 'visit_term'] : [...sendable, 'visit_term', 'issued']
}

/** Gerado pela API (termo de atendimento, documento emitido): o cliente não envia nem exclui. */
export function isGeneratedDocument(doc: { category: DocumentCategory }): boolean {
  return doc.category === 'visit_term' || doc.category === 'issued'
}

/** Nome do arquivo ao baixar: o termo (`Termo de atendimento 01/11/2026 14:05`) ganha `.pdf`. */
export function downloadFileName(doc: { name: string, content_type: string }): string {
  const name = doc.name.replace(/\//g, '-')
  return doc.content_type === 'application/pdf' && !/\.pdf$/i.test(name) ? `${name}.pdf` : name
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

  /** URL assinada de curta duração: `inline` para exibir no navegador, `attachment` para baixar. */
  const downloadUrl = async (id: string, disposition: 'inline' | 'attachment' = 'attachment') =>
    (await get<ApiResponse<DocumentDownload>>(`/documents/${id}/download`, {
      query: { disposition }
    })).data.url

  return {
    list: async (patientId: string, page = 1, category?: DocumentCategory) =>
      await get<ApiList<PatientDocument>>(`/patients/${patientId}/documents`, {
        query: { page, page_size: DOCUMENT_PAGE_SIZE, ...(category ? { category } : {}) }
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
    downloadUrl,
    /**
     * Abre o documento numa aba (inline). A aba nasce antes do await para o
     * Safari não bloqueá-la; se a URL falha, a aba fecha e o erro segue.
     */
    view: async (id: string) => {
      const tab = window.open('', '_blank')
      try {
        const url = await downloadUrl(id, 'inline')
        if (tab) {
          tab.opener = null
          tab.location.href = url
        } else {
          window.location.href = url
        }
      } catch (err) {
        tab?.close()
        throw err
      }
    },
    remove: async (id: string) => {
      await del(`/documents/${id}`)
    }
  }
}
