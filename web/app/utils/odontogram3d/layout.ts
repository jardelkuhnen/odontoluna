/**
 * Posição dos 32 dentes permanentes na arcada e abertura da mandíbula.
 * Milímetros; arcada: +X para a esquerda do paciente, +Z para a frente,
 * origem na borda dos incisivos centrais superiores. Funções puras.
 */
import { DEG, M4, V3, clamp, mix } from '~/utils/odontogram3d/math'
import type { Mat4, Vec3 } from '~/utils/odontogram3d/math'
import { toothSpec } from '~/utils/odontogram3d/teeth'
import type { Arch, ToothSpec } from '~/utils/odontogram3d/teeth'

export type CurvePoint = readonly [number, number]

/**
 * Linha das arcadas no plano oclusal, passando pelo centro das coroas. Meia
 * arcada; a outra é o espelho.
 */
export const ARCH_CURVES: Record<Arch, CurvePoint[]> = {
  upper: [[0, 0], [9, -2.2], [16, -7], [20.5, -14], [23, -22], [25.5, -32], [27.5, -42.5], [28.6, -53]],
  lower: [[0, -2.6], [7, -4.3], [13, -8], [17.5, -14.5], [20.5, -22], [23.5, -32], [25.5, -42.5], [26.8, -55]]
}

export interface SampledCurve {
  pts: Array<[number, number]>
  /** Comprimento acumulado até cada ponto de `pts`. */
  len: number[]
}

const SAMPLES_PER_SEGMENT = 24

/** Polilinha densa (Catmull-Rom) com comprimento acumulado. */
export function sampleCurve(points: readonly CurvePoint[]): SampledCurve {
  const first = points[1]!
  const last = points[points.length - 1]!
  const prev = points[points.length - 2]!
  // Ponto fantasma antes (espelho na linha média) e depois (extrapolação) para a spline.
  const pts: CurvePoint[] = [[-first[0], first[1]], ...points, [2 * last[0] - prev[0], 2 * last[1] - prev[1]]]
  const out: Array<[number, number]> = []
  for (let i = 1; i < pts.length - 2; i++) {
    const p0 = pts[i - 1]!
    const p1 = pts[i]!
    const p2 = pts[i + 1]!
    const p3 = pts[i + 2]!
    for (let s = 0; s < SAMPLES_PER_SEGMENT; s++) {
      const t = s / SAMPLES_PER_SEGMENT
      const t2 = t * t
      const t3 = t2 * t
      const f = (k: 0 | 1): number => 0.5 * ((2 * p1[k]) + (-p0[k] + p2[k]) * t
        + (2 * p0[k] - 5 * p1[k] + 4 * p2[k] - p3[k]) * t2
        + (-p0[k] + 3 * p1[k] - 3 * p2[k] + p3[k]) * t3)
      out.push([f(0), f(1)])
    }
  }
  out.push([last[0], last[1]])
  const len = [0]
  for (let i = 1; i < out.length; i++) {
    len.push(len[i - 1]! + Math.hypot(out[i]![0] - out[i - 1]![0], out[i]![1] - out[i - 1]![1]))
  }
  return { pts: out, len }
}

export interface CurveSample {
  x: number
  z: number
  /** Tangente unitária (distal), no plano XZ. */
  tx: number
  tz: number
}

/** Ponto e tangente da curva a `s` mm do início (limitado ao comprimento total). */
export function curveAt(curve: SampledCurve, s: number): CurveSample {
  const { pts, len } = curve
  const at = clamp(s, 0, len[len.length - 1]! - 1e-4)
  let i = 1
  while (i < len.length - 1 && len[i]! < at) i++
  const t = (at - len[i - 1]!) / (len[i]! - len[i - 1]! || 1)
  const a = pts[i - 1]!
  const b = pts[i]!
  const tan = V3.norm([b[0] - a[0], 0, b[1] - a[1]])
  return { x: mix(a[0], b[0], t), z: mix(a[1], b[1], t), tx: tan[0], tz: tan[2] }
}

/**
 * Altura da ponta de cada coroa (posições 1 a 8) em relação ao plano oclusal.
 * Os anteriores superiores descem e os inferiores sobem: é a sobremordida.
 */
export const TIP_LEVEL: Record<Arch, number[]> = {
  upper: [-1.3, -0.7, -0.9, 0.1, 0.25, 0.25, 0.25, 0.5],
  lower: [1.1, 1.0, 0.7, -0.1, -0.25, -0.25, -0.25, -0.4]
}

/** Inclinação do plano oclusal em relação ao crânio (plano de Frankfurt). */
export const OCCLUSAL_TILT = 8 * DEG
/** Arcada → crânio: gira em X na borda incisal; os dentes de trás sobem. */
export const ARCH_TO_SKULL: Mat4 = M4.rotX(OCCLUSAL_TILT)
/** Eixo da articulação temporomandibular, no referencial da arcada. */
export const HINGE = { y: 34, z: -88, x: 50 } as const

/** Abertura da mandíbula (radianos): gira em torno do eixo dos côndilos. */
export function jawMatrix(angle: number): Mat4 {
  return M4.mulAll(M4.translate(0, HINGE.y, HINGE.z), M4.rotX(angle), M4.translate(0, -HINGE.y, -HINGE.z))
}

export interface ToothPlacement {
  /** Número FDI. */
  tooth: number
  arch: Arch
  /** Posição na hemiarcada, 1 a 8. */
  pos: number
  /** Lado esquerdo do paciente (quadrantes 2 e 3). */
  left: boolean
  upper: boolean
  spec: ToothSpec
  /** Referencial do dente → referencial da arcada. Espelha nos quadrantes 2 e 4. */
  local: Mat4
  mirrored: boolean
}

/** Quadrante FDI da hemiarcada. */
export function quadrantOf(arch: Arch, left: boolean): 1 | 2 | 3 | 4 {
  if (arch === 'upper') return left ? 2 : 1
  return left ? 3 : 4
}

/** Posição de cada dente permanente no referencial da arcada. */
export function layoutTeeth(): ToothPlacement[] {
  const out: ToothPlacement[] = []
  for (const arch of ['upper', 'lower'] as const) {
    const curve = sampleCurve(ARCH_CURVES[arch])
    const upper = arch === 'upper'
    let walked = 0
    for (let pos = 1; pos <= 8; pos++) {
      const spec = toothSpec(arch, pos)
      const c = curveAt(curve, walked + spec.MD / 2)
      walked += spec.MD
      for (const left of [true, false]) {
        const tooth = quadrantOf(arch, left) * 10 + pos
        const sx = left ? 1 : -1
        const distal: Vec3 = [c.tx * sx, 0, c.tz]
        // Vestibular: normal da curva apontando para fora da arcada.
        const buccal: Vec3 = [-c.tz * sx, 0, c.tx]
        const occl: Vec3 = [0, upper ? -1 : 1, 0]
        const tipPoint: Vec3 = [c.x * sx, TIP_LEVEL[arch][pos - 1]!, c.z]
        const frame = M4.basis(distal, occl, buccal, tipPoint)
        // Inclinações em torno da ponta da coroa: `tilt` joga a coroa para vestibular
        // (raiz para lingual) e `tip` para mesial (raiz para distal).
        const lean = M4.mulAll(M4.rotX(spec.tilt * DEG), M4.rotZ(spec.tip * DEG))
        const local = M4.mulAll(frame, lean, M4.translate(0, -spec.CH, 0))
        out.push({ tooth, arch, pos, left, upper, spec, local, mirrored: M4.det3(local) < 0 })
      }
    }
  }
  return out
}
