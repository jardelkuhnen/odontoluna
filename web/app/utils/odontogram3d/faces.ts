/**
 * Qual das cinco faces um ponto da coroa pertence. É a mesma regra do shader
 * (`faceOf`, em `gl/`), em TypeScript, para teste de unidade e para uso fora
 * da GPU. Referencial local do dente: +X distal, +Y oclusal, +Z vestibular.
 */
import type { OdontogramSurface } from '~/types/api'
import type { Vec3 } from '~/utils/odontogram3d/math'
import { POSTERIOR_PROFILE, TABLE_EDGE_BLEND, isPosterior } from '~/utils/odontogram3d/teeth'
import type { ToothSpec } from '~/utils/odontogram3d/teeth'

/** Normal com `y` acima disto (≈ 58° da horizontal) é face oclusal ou incisal. */
export const TABLE_NORMAL_Y = 0.52
/** Meia-largura (fração) da mesa oclusal que conta como face oclusal; o resto é parede. */
export const TABLE_CENTER = 0.5
/** Fração da altura da coroa, nos anteriores, a partir da qual é borda incisal. */
export const INCISAL_FROM = 0.84

/** Mesma ordem usada pelo shader e pelo buffer de cores por face. */
export const FACE_ORDER: readonly OdontogramSurface[] = ['occlusal', 'buccal', 'lingual', 'mesial', 'distal']

export interface CrownFaceParams {
  /** Altura da coroa. */
  height: number
  incisalFrom: number
  /** Meia-largura da mesa oclusal em X e Z (posteriores); `null` nos anteriores. */
  table: readonly [number, number] | null
}

const rim = (k: number): number => k + (1 - k) * TABLE_EDGE_BLEND

/** Parâmetros que `faceAt` precisa de um dente. */
export function crownFaceParams(spec: ToothSpec): CrownFaceParams {
  if (!isPosterior(spec)) return { height: spec.CH, incisalFrom: INCISAL_FROM, table: null }
  const P = spec.cls === 'molar' ? POSTERIOR_PROFILE.molar : POSTERIOR_PROFILE.premolar
  return { height: spec.CH, incisalFrom: 0, table: [spec.MD / 2 * rim(P.kA), spec.BL / 2 * rim(P.kB)] }
}

/** Face de um ponto da superfície: `n` normal local, `p` ponto local. */
export function faceAt(n: Vec3, p: Vec3, crown: CrownFaceParams): OdontogramSurface {
  if (crown.table) {
    if (n[1] > TABLE_NORMAL_Y) {
      const qx = p[0] / crown.table[0]
      const qz = p[2] / crown.table[1]
      if (Math.max(Math.abs(qx), Math.abs(qz)) < TABLE_CENTER) return 'occlusal'
      if (Math.abs(qz) >= Math.abs(qx)) return qz > 0 ? 'buccal' : 'lingual'
      return qx < 0 ? 'mesial' : 'distal'
    }
  } else if (n[1] > TABLE_NORMAL_Y || p[1] > crown.height * crown.incisalFrom) {
    return 'occlusal'
  }
  if (Math.abs(n[2]) >= Math.abs(n[0])) return n[2] > 0 ? 'buccal' : 'lingual'
  return n[0] < 0 ? 'mesial' : 'distal'
}
