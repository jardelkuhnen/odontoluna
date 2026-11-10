/**
 * Geometria procedural dos dentes permanentes. Tudo em milímetros, no
 * referencial local do dente: +X distal, +Y oclusal/incisal, +Z vestibular;
 * origem no colo (junção cemento-esmalte). O espelhamento esquerdo/direito
 * sai da matriz de modelo (ver `layout.ts`), então "distal = +X" vale para os
 * 32 dentes.
 *
 * Medidas médias de coroa e raiz (Wheeler). O formato é uma aproximação
 * estilizada, para ilustrar e localizar marcações, não para medir (ADR 0011).
 * Funções puras, sem DOM nem WebGL.
 */
import { MeshBuilder, mergeMeshes } from '~/utils/odontogram3d/mesh'
import type { Mesh } from '~/utils/odontogram3d/mesh'
import { clamp, mix, smoothstep } from '~/utils/odontogram3d/math'
import type { Vec3 } from '~/utils/odontogram3d/math'
import { isUpper } from '~/utils/odontogram'

export type Arch = 'upper' | 'lower'
export type ToothClass = 'incisor' | 'canine' | 'premolar' | 'molar'

/** Cúspide: posição (p, q) na mesa oclusal, de -0,5 a 0,5, e altura relativa. */
export interface Cusp { p: number, q: number, h: number }

/**
 * Raiz: eixo que desce do colo, com deslocamento linear (`sx`, `sz`) e curva
 * (`bx`, `bz`) até o ápice; `ra` e `rb` são os raios em X e Z; `k` é a fração
 * do raio que sobra no ápice; `start` (mm abaixo do colo) só nos
 * multirradiculares.
 */
export interface RootSpec {
  x: number
  z: number
  sx: number
  sz: number
  bx: number
  bz: number
  k: number
  len: number
  ra: number
  rb: number
  start?: number
}

interface ToothBase {
  /** Largura mésio-distal, espessura vestíbulo-lingual e altura da coroa. */
  MD: number
  BL: number
  CH: number
  /** Largura e espessura no colo. */
  cMD: number
  cBL: number
  /** Inclinação para vestibular e para mesial (graus). */
  tilt: number
  tip: number
  roots: RootSpec[]
}

/** Incisivos e caninos: cunha com borda incisal. */
export interface AnteriorSpec extends ToothBase {
  cls: 'incisor' | 'canine'
  /** Espessura da borda incisal e inclinação da face vestibular. */
  edge: number
  lean: number
}

/** Pré-molares e molares: mesa oclusal com cúspides. */
export interface PosteriorSpec extends ToothBase {
  cls: 'premolar' | 'molar'
  cusps: Cusp[]
  /** Tronco radicular até a furca, nos multirradiculares. */
  trunk?: number
}

export type ToothSpec = AnteriorSpec | PosteriorSpec

export function isPosterior(spec: ToothSpec): spec is PosteriorSpec {
  return spec.cls === 'premolar' || spec.cls === 'molar'
}

const cusp = (p: number, q: number, h: number): Cusp => ({ p, q, h })

const root = (o: Pick<RootSpec, 'len' | 'ra' | 'rb'> & Partial<RootSpec>): RootSpec => ({
  x: 0, z: 0, sx: 0, sz: 0, bx: 0, bz: 0, k: 0.30, ...o
})

/** Os 8 dentes de cada arcada, da posição 1 (incisivo central) à 8 (terceiro molar). */
export const TOOTH_SPECS: Record<Arch, ToothSpec[]> = {
  upper: [
    { cls: 'incisor', MD: 8.5, BL: 7.0, CH: 10.5, cMD: 6.4, cBL: 6.0, edge: 1.0, lean: 1.5, tilt: 28, tip: 2,
      roots: [root({ len: 13, ra: 3.1, rb: 2.9, bx: 0.7 })] },
    { cls: 'incisor', MD: 6.5, BL: 6.0, CH: 9.3, cMD: 4.8, cBL: 5.0, edge: 0.9, lean: 1.3, tilt: 26, tip: 5,
      roots: [root({ len: 13, ra: 2.3, rb: 2.5, bx: 1.1 })] },
    { cls: 'canine', MD: 7.6, BL: 8.0, CH: 10.4, cMD: 5.6, cBL: 7.0, edge: 1.3, lean: 1.4, tilt: 17, tip: 7,
      roots: [root({ len: 17, ra: 2.7, rb: 3.5, bx: 0.9 })] },
    { cls: 'premolar', MD: 7.0, BL: 9.0, CH: 8.5, cMD: 5.0, cBL: 8.0, tilt: 9, tip: 2,
      cusps: [cusp(0, 0.5, 1), cusp(0, -0.52, 0.86)], trunk: 5.5,
      roots: [root({ z: 1.9, len: 13.6, ra: 1.9, rb: 1.8, sz: 0.8, start: 3.2 }), root({ z: -1.9, len: 13.0, ra: 1.9, rb: 1.8, sz: -0.9, start: 3.2 })] },
    { cls: 'premolar', MD: 6.8, BL: 9.0, CH: 8.3, cMD: 5.0, cBL: 8.0, tilt: 7, tip: 2,
      cusps: [cusp(0, 0.5, 1), cusp(0, -0.52, 0.92)],
      roots: [root({ len: 14, ra: 2.4, rb: 3.9, bx: 0.9 })] },
    { cls: 'molar', MD: 10.2, BL: 11.0, CH: 7.5, cMD: 8.0, cBL: 10.0, tilt: 6, tip: 3,
      cusps: [cusp(-0.5, 0.52, 1), cusp(0.5, 0.52, 0.94), cusp(-0.46, -0.5, 1.02), cusp(0.54, -0.5, 0.82)], trunk: 4.6,
      roots: [
        root({ x: -2.2, z: 2.5, len: 12.2, ra: 1.7, rb: 2.4, sx: -1.3, sz: 1.1, bx: 1.3, start: 2.6 }),
        root({ x: 2.3, z: 2.4, len: 11.6, ra: 1.6, rb: 2.0, sx: 1.3, sz: 0.8, bx: -0.7, start: 2.6 }),
        root({ x: 0, z: -2.9, len: 13.2, ra: 2.4, rb: 2.0, sz: -3.4, bz: 1.2, start: 2.6 })] },
    { cls: 'molar', MD: 9.2, BL: 11.0, CH: 7.0, cMD: 7.2, cBL: 10.0, tilt: 7, tip: 3,
      cusps: [cusp(-0.5, 0.52, 1), cusp(0.5, 0.52, 0.9), cusp(-0.46, -0.5, 1), cusp(0.54, -0.5, 0.74)], trunk: 5.0,
      roots: [
        root({ x: -1.95, z: 2.3, len: 11.6, ra: 1.6, rb: 2.2, sx: -0.75, sz: 0.5, bx: 1.1, start: 3.0 }),
        root({ x: 2.0, z: 2.2, len: 11.0, ra: 1.5, rb: 1.9, sx: 0.7, sz: 0.3, bx: 0.3, start: 3.0 }),
        root({ x: 0, z: -2.7, len: 12.2, ra: 2.2, rb: 1.9, sz: -2.0, bz: 0.8, start: 3.0 })] },
    { cls: 'molar', MD: 8.6, BL: 10.2, CH: 6.5, cMD: 6.8, cBL: 9.4, tilt: 8, tip: 4,
      cusps: [cusp(-0.48, 0.5, 1), cusp(0.48, 0.5, 0.84), cusp(-0.2, -0.5, 0.96)], trunk: 6.5,
      roots: [root({ len: 11, ra: 3.0, rb: 3.6, bx: 2.0, start: 4.0 })] }
  ],
  lower: [
    { cls: 'incisor', MD: 5.2, BL: 6.0, CH: 9.2, cMD: 3.6, cBL: 5.3, edge: 0.8, lean: 2.0, tilt: 15, tip: 1,
      roots: [root({ len: 12.5, ra: 1.75, rb: 2.7, bx: 0.3 })] },
    { cls: 'incisor', MD: 5.8, BL: 6.5, CH: 9.6, cMD: 4.0, cBL: 5.8, edge: 0.8, lean: 2.1, tilt: 14, tip: 2,
      roots: [root({ len: 14, ra: 1.95, rb: 2.9, bx: 0.5 })] },
    { cls: 'canine', MD: 7.0, BL: 7.6, CH: 11.0, cMD: 5.4, cBL: 7.0, edge: 1.2, lean: 2.0, tilt: 8, tip: 4,
      roots: [root({ len: 16, ra: 2.6, rb: 3.5, bx: 0.7 })] },
    { cls: 'premolar', MD: 7.0, BL: 7.6, CH: 8.5, cMD: 5.0, cBL: 6.5, tilt: -3, tip: 3,
      cusps: [cusp(0, 0.42, 1), cusp(0, -0.56, 0.62)],
      roots: [root({ len: 14, ra: 2.4, rb: 3.2, bx: 0.6 })] },
    { cls: 'premolar', MD: 7.2, BL: 8.0, CH: 8.0, cMD: 5.0, cBL: 7.0, tilt: -6, tip: 3,
      cusps: [cusp(0, 0.46, 1), cusp(0, -0.54, 0.8)],
      roots: [root({ len: 14.5, ra: 2.4, rb: 3.4, bx: 0.7 })] },
    { cls: 'molar', MD: 11.0, BL: 10.4, CH: 7.5, cMD: 9.0, cBL: 9.0, tilt: -10, tip: 3,
      cusps: [cusp(-0.6, 0.5, 1), cusp(0.02, 0.54, 0.96), cusp(0.64, 0.36, 0.8), cusp(-0.5, -0.5, 1.02), cusp(0.44, -0.5, 0.94)], trunk: 4.2,
      roots: [
        root({ x: -2.35, len: 14, ra: 2.1, rb: 4.0, sx: -1.45, bx: 1.8, start: 2.2 }),
        root({ x: 2.4, len: 13, ra: 2.0, rb: 3.4, sx: 2.0, bx: 0.2, start: 2.2 })] },
    { cls: 'molar', MD: 10.4, BL: 10.0, CH: 7.0, cMD: 8.2, cBL: 9.0, tilt: -13, tip: 4,
      cusps: [cusp(-0.5, 0.5, 1), cusp(0.5, 0.5, 0.94), cusp(-0.5, -0.5, 1), cusp(0.5, -0.5, 0.92)], trunk: 4.4,
      roots: [
        root({ x: -2.1, len: 13, ra: 1.95, rb: 3.8, sx: -0.8, bx: 1.5, start: 2.4 }),
        root({ x: 2.1, len: 12.5, ra: 1.9, rb: 3.1, sx: 1.1, bx: 0.9, start: 2.4 })] },
    { cls: 'molar', MD: 10.0, BL: 9.6, CH: 6.8, cMD: 7.8, cBL: 8.8, tilt: -15, tip: 6,
      cusps: [cusp(-0.5, 0.5, 1), cusp(0.5, 0.5, 0.88), cusp(-0.5, -0.5, 0.96), cusp(0.5, -0.5, 0.84)], trunk: 5.0,
      roots: [
        root({ x: -1.9, len: 11, ra: 1.9, rb: 3.3, sx: -0.3, bx: 2.1, start: 3.0 }),
        root({ x: 1.9, len: 10.5, ra: 1.8, rb: 2.9, sx: 0.3, bx: 1.9, start: 3.0 })] }
  ]
}

/** Especificação do dente na arcada `arch`, posição 1 a 8 (1 = incisivo central). */
export function toothSpec(arch: Arch, pos: number): ToothSpec {
  const spec = TOOTH_SPECS[arch][pos - 1]
  if (!spec || !Number.isInteger(pos)) throw new RangeError(`Posição de dente inválida: ${pos}`)
  return spec
}

/** Especificação de um dente permanente pelo número FDI (11–18, 21–28, 31–38, 41–48). */
export function specOf(tooth: number): ToothSpec {
  return toothSpec(isUpper(tooth) ? 'upper' : 'lower', tooth % 10)
}

/* --- Coroa ----------------------------------------------------------------- */

/** Nível de detalhe das malhas: `arch` para a arcada, `close` para o corte. */
export interface Detail {
  seg: number
  wall: number
  shoulder: number
  cap: number
  rootSeg: number
  rootRings: number
}

export const DETAIL: Record<'arch' | 'close', Detail> = {
  arch: { seg: 26, wall: 5, shoulder: 5, cap: 6, rootSeg: 14, rootRings: 9 },
  close: { seg: 56, wall: 9, shoulder: 9, cap: 12, rootSeg: 28, rootRings: 18 }
}

/**
 * Perfil da coroa dos posteriores: a parede sobe do colo até `ta`/`tb` (fração
 * da altura), a largura máxima vem do bojo e `kA`/`kB` é a fração dela que
 * sobra na mesa oclusal. Também define a mesa que decide as faces (`faces.ts`).
 */
export const POSTERIOR_PROFILE = {
  molar: { ta: 0.60, kA: 0.90, tb: 0.40, kB: 0.64 },
  premolar: { ta: 0.62, kA: 0.84, tb: 0.42, kB: 0.60 }
} as const

/** Fração do raio do ombro que fica na borda da mesa oclusal. */
export const TABLE_EDGE_BLEND = 0.1726

const spow = (v: number, e: number): number => Math.sign(v) * Math.pow(Math.abs(v), e)

/** Altura oclusal (fração da coroa) num ponto normalizado da mesa oclusal: cúspides, sulcos e fossa. */
export function occlusalHeight(spec: PosteriorSpec, p: number, q: number): number {
  const molar = spec.cls === 'molar'
  const base = molar ? 0.74 : 0.68
  const amp = molar ? 0.26 : 0.32
  const sigma = molar ? 0.32 : 0.36
  let h = base
  for (const c of spec.cusps) {
    const dp = p - c.p * 1.2
    const dq = q - c.q * 1.22
    h += amp * c.h * Math.exp(-(dp * dp + dq * dq) / (2 * sigma * sigma))
  }
  h -= (molar ? 0.06 : 0.05) * Math.exp(-(p * p * (molar ? 1 : 0.25) + q * q) / (2 * 0.26 * 0.26))
  return h
}

/**
 * Pré-molares e molares: parede cervical → bojo → ombro arredondado → mesa
 * oclusal com cúspides. O bojo fica mais alto nas faces proximais (área de
 * contato) do que na vestibular e na lingual. `inset` (mm) encolhe a coroa por
 * dentro: é o núcleo de dentina sob o esmalte.
 */
export function posteriorCrown(spec: PosteriorSpec, d: Detail, inset = 0): Mesh {
  const { cMD, cBL } = spec
  const MD = spec.MD - 1.6 * inset
  const BL = spec.BL - 1.6 * inset
  const CH = spec.CH - inset
  const molar = spec.cls === 'molar'
  const e = 2 / (molar ? 3.1 : 2.35)
  const P = molar ? POSTERIOR_PROFILE.molar : POSTERIOR_PROFILE.premolar
  const profile = (tau: number, tc: number, r0: number, r1: number, k: number): number => {
    if (tau <= tc) return r0 + (r1 - r0) * Math.sin((Math.PI / 2) * (tau / tc))
    const s = ((tau - tc) / (1 - tc)) * 0.985
    return r1 * (k + (1 - k) * Math.sqrt(1 - s * s))
  }
  const unit: Array<[number, number]> = []
  for (let j = 0; j < d.seg; j++) {
    const u = (j / d.seg) * Math.PI * 2
    unit.push([spow(Math.cos(u), e), spow(Math.sin(u), e)])
  }
  const rim = unit.map(([p, q]) => CH * occlusalHeight(spec, p, q))
  const rows = d.wall + d.shoulder
  const rings: Vec3[][] = []
  let a = 0
  let b = 0
  for (let i = 0; i <= rows; i++) {
    const tau = 1 - Math.pow(1 - i / rows, 1.7)
    a = profile(tau, P.ta, cMD / 2, MD / 2, P.kA)
    b = profile(tau, P.tb, cBL / 2, BL / 2, P.kB)
    rings.push(unit.map(([p, q], j) => [a * p, tau * rim[j]!, b * q] as Vec3))
  }
  for (let i = 1; i < d.cap; i++) {
    const s = 1 - i / d.cap
    rings.push(unit.map(([p, q]) => [a * p * s, CH * occlusalHeight(spec, p * s, q * s), b * q * s] as Vec3))
  }
  return new MeshBuilder().rings(rings, [0, 0, 0], [0, CH * occlusalHeight(spec, 0, 0), 0]).build()
}

/** Incisivos e caninos: cunha com cíngulo na lingual, borda incisal fina (ou ponta de cúspide). */
export function anteriorCrown(spec: AnteriorSpec, d: Detail, inset = 0): Mesh {
  const { MD, BL, cMD, cBL, edge, lean } = spec
  const CH = spec.CH - 1.7 * inset
  const canine = spec.cls === 'canine'
  const e = 2 / 2.4
  const a0 = cMD / 2
  const a1 = MD / 2
  const b0 = cBL / 2
  const tc = canine ? 0.58 : 0.72
  const rows = d.wall + d.shoulder
  const rings: Vec3[][] = []
  for (let i = 0; i <= rows; i++) {
    const t = Math.pow(i / rows, 0.9)
    const cut = inset * smoothstep(0, 0.3, t)
    // Espessura vestíbulo-lingual: cresce até o cíngulo e afina até a borda.
    const s = clamp((t - 0.2) / 0.8, 0, 1)
    let th = t < 0.2 ? mix(cBL, BL, Math.sin((Math.PI / 2) * (t / 0.2))) : edge + (BL - edge) * Math.pow(1 - s, canine ? 1.25 : 1.55)
    th = Math.max(0.3, th - 2 * cut)
    const zLab = b0 + 0.45 * Math.sin(Math.PI * Math.pow(t, 0.8)) - lean * t * t - cut
    const b = th / 2
    const zc = zLab - b
    // Largura mésio-distal: abre até a área de contato e fecha (pouco no incisivo, muito no canino).
    let a = a0 + (a1 - a0) * Math.sin((Math.PI / 2) * Math.min(t / tc, 1))
    if (t > tc) {
      const k = (t - tc) / (1 - tc)
      a *= canine ? 1 - 0.80 * Math.pow(k, 1.5) : 1 - 0.05 * k * k
    }
    a = Math.max(0.3, a - cut)
    const ring: Vec3[] = []
    for (let j = 0; j < d.seg; j++) {
      const u = (j / d.seg) * Math.PI * 2
      const cu = Math.cos(u)
      const p = spow(cu, e)
      const q = spow(Math.sin(u), e)
      // Ângulos incisais arredondados: o distal (+X) mais que o mesial.
      const round = canine ? 0 : (cu > 0 ? 0.11 : 0.045) * MD * Math.pow(Math.abs(cu), 5) * smoothstep(0.55, 1, t)
      ring.push([a * p, CH * t - round, zc + b * q])
    }
    rings.push(ring)
  }
  const top = rings[rings.length - 1]!
  const cz = top.reduce((sum, pt) => sum + pt[2], 0) / top.length
  return new MeshBuilder().rings(rings, [0, 0, 0], [0, CH + (canine ? 0.25 : 0.05), cz]).build()
}

export function buildCrown(spec: ToothSpec, d: Detail, inset = 0): Mesh {
  return isPosterior(spec) ? posteriorCrown(spec, d, inset) : anteriorCrown(spec, d, inset)
}

/* --- Raízes ----------------------------------------------------------------- */

/** Eixo da raiz no parâmetro `w` (0 no topo, 1 no ápice). */
export function rootAxis(r: RootSpec, w: number, yTop: number): [number, number, number] {
  return [r.x + r.sx * w + r.bx * w * w, yTop - (yTop + r.len) * w, r.z + r.sz * w + r.bz * w * w]
}

export interface RootTubeOptions {
  /** Altura do topo (padrão: `-start`, ou 0,25 nos unirradiculares). */
  yTop?: number
  /** Trecho do eixo, de 0 (topo) a 1 (ápice). */
  w0?: number
  w1?: number
  /** Soma ao raio: negativo, dentina sob o cemento; positivo, ligamento periodontal. */
  grow?: number
  /** Troca o perfil pelo do canal radicular. */
  canal?: boolean
  canalScale?: number
}

/** Tubo cônico fechado ao longo do eixo da raiz. */
export function buildRootTube(r: RootSpec, d: Detail, o: RootTubeOptions = {}): Mesh {
  const yTop = o.yTop ?? (r.start ? -r.start : 0.25)
  const w0 = o.w0 ?? 0
  const w1 = o.w1 ?? 1
  const grow = o.grow ?? 0
  const rings: Vec3[][] = []
  for (let i = 0; i < d.rootRings; i++) {
    const w = w0 + (w1 - w0) * (i / d.rootRings)
    const c = rootAxis(r, w, yTop)
    const capK = w < 0.88 ? 1 : Math.sqrt(Math.max(0, 1 - Math.pow((w - 0.88) / 0.12, 2)))
    let ra: number
    let rb: number
    if (o.canal) {
      ra = rb = (0.62 - 0.42 * w) * (o.canalScale ?? 1)
      if (r.rb > r.ra * 1.5) rb *= 1.7
    } else {
      // Nos multirradiculares a raiz nasce estreita, de dentro do tronco, e abre logo abaixo da furca.
      const neck = r.start ? 0.6 + 0.4 * smoothstep(0, 0.16, w) : 1
      const taper = (1 - (1 - r.k) * Math.pow(w, 1.25)) * Math.max(capK, 0.12) * neck
      ra = Math.max(r.ra * taper + grow, 0.08)
      rb = Math.max(r.rb * taper + grow, 0.08)
    }
    const ring: Vec3[] = []
    for (let j = 0; j < d.rootSeg; j++) {
      const u = (j / d.rootSeg) * Math.PI * 2
      ring.push([c[0] + ra * Math.cos(u), c[1], c[2] + rb * Math.sin(u)])
    }
    rings.push(ring)
  }
  const top = rootAxis(r, w0, yTop)
  const apex = rootAxis(r, w1, yTop)
  if (!o.canal) apex[1] -= Math.max(grow, 0)
  return new MeshBuilder().rings(rings, top, apex).build()
}

/** Tronco radicular dos multirradiculares: do colo até a furca. */
export function buildTrunk(spec: PosteriorSpec & { trunk: number }, d: Detail, grow = 0): Mesh {
  const len = spec.trunk
  const rings: Vec3[][] = []
  const a = spec.cMD / 2 * 0.985 + grow
  const b = spec.cBL / 2 * 0.985 + grow
  const e = 2 / 2.6
  const steps = Math.max(4, Math.round(d.rootRings * 0.6))
  for (let i = 0; i <= steps; i++) {
    const w = i / steps
    const k = (1 - 0.07 * w) * (w < 0.72 ? 1 : Math.sqrt(Math.max(0.05, 1 - Math.pow((w - 0.72) / 0.32, 2))))
    const ring: Vec3[] = []
    for (let j = 0; j < d.rootSeg; j++) {
      const u = (j / d.rootSeg) * Math.PI * 2
      ring.push([a * k * spow(Math.cos(u), e), 0.25 - (len + 0.25) * w, b * k * spow(Math.sin(u), e)])
    }
    rings.push(ring)
  }
  return new MeshBuilder().rings(rings, [0, 0.25, 0], [0, -len - Math.max(grow, 0), 0]).build()
}

/** Raízes e tronco juntos numa malha só. */
export function buildRootsMesh(spec: ToothSpec, d: Detail, o: RootTubeOptions = {}): Mesh {
  const parts = spec.roots.map(r => buildRootTube(r, d, o))
  if (isPosterior(spec) && spec.trunk && !o.canal) parts.push(buildTrunk({ ...spec, trunk: spec.trunk }, d, o.grow ?? 0))
  return mergeMeshes(parts)
}

/** Dente da arcada: coroa e raízes numa malha só (a cor muda no colo, pelo Y local). */
export function buildToothMesh(spec: ToothSpec, d: Detail = DETAIL.arch): Mesh {
  return mergeMeshes([buildCrown(spec, d), buildRootsMesh(spec, d)])
}

/* --- Peças das marcações ---------------------------------------------------- */

/** Implante: parafuso com roscas e pilar protético (malhas separadas, já juntas). A coroa vem do próprio dente. */
export function buildImplantMesh(spec: ToothSpec): Mesh {
  const L = Math.min(11.5, spec.roots[0]!.len - 2)
  const R = Math.min(2.1, spec.cMD / 2 - 0.7)
  const rings: Vec3[][] = []
  const steps = 44
  const seg = 16
  for (let i = 0; i <= steps; i++) {
    const w = i / steps
    const y = -1.2 - L * w
    const thread = 0.26 * Math.max(0, Math.sin(w * Math.PI * 2 * 7)) * smoothstep(0, 0.08, w)
    const taper = w < 0.75 ? 1 : 1 - 0.45 * Math.pow((w - 0.75) / 0.25, 1.6)
    const rr = (R * 0.86 + thread) * taper
    const ring: Vec3[] = []
    for (let j = 0; j < seg; j++) {
      const u = (j / seg) * Math.PI * 2
      ring.push([rr * Math.cos(u), y, rr * Math.sin(u)])
    }
    rings.push(ring)
  }
  const screw = new MeshBuilder().rings(rings, [0, -1.2, 0], [0, -1.2 - L - 0.3, 0]).build()
  const ab: Vec3[][] = []
  for (let i = 0; i <= 6; i++) {
    const w = i / 6
    const y = -1.3 + (spec.CH * 0.55 + 1.3) * w
    const rr = (R * 0.95) * (1 - 0.42 * w)
    const ring: Vec3[] = []
    for (let j = 0; j < seg; j++) {
      const u = (j / seg) * Math.PI * 2
      ring.push([rr * Math.cos(u), y, rr * Math.sin(u)])
    }
    ab.push(ring)
  }
  const abutment = new MeshBuilder().rings(ab, [0, -1.3, 0], [0, spec.CH * 0.55, 0]).build()
  return mergeMeshes([screw, abutment])
}

/** Bráquete: bloquinho na face vestibular, a meia altura da coroa. */
export function buildBracketMesh(spec: ToothSpec): Mesh {
  const w = Math.min(3.4, spec.MD * 0.46)
  const h = 2.9
  const t = 1.5
  const y = spec.CH * 0.52
  // A face vestibular fica em z = cBL/2 + bojo − inclinação; aproxima pelo meio da coroa.
  const z = isPosterior(spec) ? spec.BL / 2 * 0.97 : spec.cBL / 2 + 0.40 - spec.lean * 0.27
  const b = new MeshBuilder()
  // Quatro vértices por face (sem compartilhar) para as arestas ficarem vivas.
  const face = (...pts: Vec3[]) => {
    const v = pts.map(p => b.vertex(p[0], p[1], p[2]))
    b.quad(v[0]!, v[1]!, v[2]!, v[3]!)
  }
  const box = (x0: number, x1: number, y0: number, y1: number, z0: number, z1: number) => {
    face([x0, y0, z0], [x0, y1, z0], [x1, y1, z0], [x1, y0, z0])
    face([x0, y0, z1], [x1, y0, z1], [x1, y1, z1], [x0, y1, z1])
    face([x0, y0, z0], [x1, y0, z0], [x1, y0, z1], [x0, y0, z1])
    face([x0, y1, z0], [x0, y1, z1], [x1, y1, z1], [x1, y1, z0])
    face([x0, y0, z0], [x0, y0, z1], [x0, y1, z1], [x0, y1, z0])
    face([x1, y0, z0], [x1, y1, z0], [x1, y1, z1], [x1, y0, z1])
  }
  box(-w / 2, w / 2, y - h / 2, y + h / 2, z - 0.5, z + t * 0.45)
  box(-w / 2 - 0.25, w / 2 + 0.25, y - h / 2 - 0.2, y - h / 2 + 0.75, z + t * 0.3, z + t)
  box(-w / 2 - 0.25, w / 2 + 0.25, y + h / 2 - 0.75, y + h / 2 + 0.2, z + t * 0.3, z + t)
  return b.build()
}

/** Ponto do contorno externo da coroa na altura `y` e direção `u` (busca na malha). */
export function crownRadiusAt(spec: ToothSpec, crown: Mesh, y: number, u: number): Vec3 {
  const dx = Math.cos(u)
  const dz = Math.sin(u)
  let best = 0
  const p = crown.positions
  for (let k = 0; k < p.length; k += 3) {
    if (Math.abs(p[k + 1]! - y) > spec.CH * 0.12) continue
    const r = p[k]! * dx + p[k + 2]! * dz
    const side = Math.abs(-p[k]! * dz + p[k + 2]! * dx)
    if (side < 1.1 && r > best) best = r
  }
  return [best * dx, y, best * dz]
}

/** Banda ortodôntica: anel em volta da coroa, um pouco acima do bojo. */
export function buildBandMesh(spec: ToothSpec): Mesh {
  const d = DETAIL.arch
  const crown = buildCrown(spec, { ...d, seg: 40 })
  // Reaproveita o contorno da coroa em duas alturas e empurra para fora.
  const y0 = spec.CH * 0.30
  const y1 = spec.CH * 0.62
  const off = 0.28
  const outline = (y: number): Vec3[] => {
    const pts: Vec3[] = []
    const n = 40
    for (let j = 0; j < n; j++) {
      const u = (j / n) * Math.PI * 2
      pts.push(crownRadiusAt(spec, crown, y, u))
    }
    return pts
  }
  const lo = outline(y0)
  const hi = outline(y1)
  const grow = (p: Vec3, y: number, k = 1): Vec3 => {
    const f = (1 + off / Math.hypot(p[0], p[2])) * k
    return [p[0] * f, y, p[2] * f]
  }
  const rings: Vec3[][] = [
    lo.map(p => grow(p, y0 - 0.05, 0.985)),
    lo.map(p => grow(p, y0)),
    hi.map(p => grow(p, y1)),
    hi.map(p => grow(p, y1 + 0.05, 0.985))
  ]
  return new MeshBuilder().rings(rings, [0, y0, 0], [0, y1, 0]).build()
}
