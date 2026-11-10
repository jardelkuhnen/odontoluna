/**
 * Crânio e mandíbula procedurais. Cada osso é um campo de distância (SDF)
 * montado com primitivas simples (elipsoides, cápsulas) unidas com suavização,
 * e vira malha por surface nets (`sdf.ts`). Os alvéolos saem da posição real
 * de cada raiz, então osso e dentes sempre se encaixam.
 *
 * Referenciais: o crânio fica no plano de Frankfurt (S); a maxila alveolar e a
 * mandíbula são descritas no referencial da arcada (A), inclinado 8°.
 * Anatomia aproximada, para ilustrar (ADR 0011).
 */
import { M4, clamp } from '~/utils/odontogram3d/math'
import type { Mat4 } from '~/utils/odontogram3d/math'
import { OCCLUSAL_TILT } from '~/utils/odontogram3d/layout'
import type { ToothPlacement } from '~/utils/odontogram3d/layout'
import {
  sdCapsule, sdEllipsoid, sdOvalSegment, sdPolygon, smax, smin, surfaceNets
} from '~/utils/odontogram3d/sdf'
import type { Sdf, SdfBox } from '~/utils/odontogram3d/sdf'
import { isPosterior, rootAxis } from '~/utils/odontogram3d/teeth'
import type { Arch } from '~/utils/odontogram3d/teeth'
import type { Mesh } from '~/utils/odontogram3d/mesh'

/** Cápsula de alvéolo: ponto a, ponto b e raio. */
export type SocketCapsule = readonly [number, number, number, number, number, number, number]

export interface Socket {
  /** Arcada → dente. */
  inv: Mat4
  caps: SocketCapsule[]
  /** Alcance (mm abaixo do colo) e centro vertical, para descartar rápido pontos distantes. */
  reach: number
  cy: number
}

/** Folga do osso em volta de tronco e raízes (mm) e profundidade da crista alveolar abaixo do colo. */
const SOCKET_MARGIN = 1.9
const TRUNK_MARGIN = 1.6
const CREST_DEPTH = 1.6

/**
 * Para cada dente do lado esquerdo: a matriz arcada → dente e as cápsulas que
 * envolvem tronco e raízes. O osso é a união delas, cortada na crista alveolar
 * (1,6 mm abaixo do colo).
 */
export function socketsFor(layout: readonly ToothPlacement[], arch: Arch): Socket[] {
  return layout.filter(t => t.arch === arch && t.left).map((t) => {
    const s = t.spec
    const caps: SocketCapsule[] = []
    if (isPosterior(s) && s.trunk) caps.push([0, 0, 0, 0, -s.trunk, 0, Math.max(s.cMD, s.cBL) / 2 + TRUNK_MARGIN])
    for (const r of s.roots) {
      const yTop = r.start ? -r.start : 0.25
      const a = rootAxis(r, 0, yTop)
      const m = rootAxis(r, 0.55, yTop)
      const b = rootAxis(r, 1, yTop)
      const rad = Math.max(r.ra, r.rb)
      caps.push([a[0], a[1], a[2], m[0], m[1], m[2], rad + SOCKET_MARGIN])
      caps.push([m[0], m[1], m[2], b[0], b[1] - 0.8, b[2], rad * 0.62 + SOCKET_MARGIN])
    }
    const reach = Math.max(...s.roots.map(r => r.len)) + 8
    return { inv: M4.invert(t.local), caps, reach, cy: -reach / 2 + 2 }
  })
}

/** Distância do ponto (no referencial da arcada) ao osso dos alvéolos. */
export function sdSockets(sockets: readonly Socket[], x: number, y: number, z: number): number {
  let d = 1e9
  for (const s of sockets) {
    const m = s.inv
    const lx = m[0]! * x + m[4]! * y + m[8]! * z + m[12]!
    const ly = m[1]! * x + m[5]! * y + m[9]! * z + m[13]!
    const lz = m[2]! * x + m[6]! * y + m[10]! * z + m[14]!
    // Longe do dente: a distância ao centro já basta como cota.
    const far = Math.hypot(lx, ly - s.cy, lz) - s.reach
    if (far > 6) continue
    let t = 1e9
    for (const c of s.caps) t = Math.min(t, sdCapsule(lx, ly, lz, c[0], c[1], c[2], c[3], c[4], c[5], c[6]))
    t = smax(t, ly + CREST_DEPTH, 1.2)
    d = smin(d, t, 3.2)
  }
  return d
}

const COS_T = Math.cos(OCCLUSAL_TILT)
const SIN_T = Math.sin(OCCLUSAL_TILT)

/* --- Crânio (neurocrânio, face e processo alveolar superior) ---------------- */

export function makeSkullSdf(layout: readonly ToothPlacement[]): Sdf {
  const sockets = socketsFor(layout, 'upper')
  return function sdSkull(px, y, z) {
    const x = Math.abs(px)
    // Calota e base do crânio.
    let d = sdEllipsoid(x, y, z, 0, 100, -98, 72, 68, 92)
    d = smin(d, sdEllipsoid(x, y, z, 0, 76, -148, 54, 44, 40), 14)
    d = smin(d, sdEllipsoid(x, y, z, 0, 106, -46, 57, 50, 44), 16) // frontal: testa larga
    if (y < 80 && z > -135) d = smin(d, sdCapsule(x, y, z, 58, 56, -104, 54, 37, -100, 8), 7)
    if (z > -118 && y < 112) {
      // Face.
      let f = sdCapsule(x, y, z, 0, 87, -5, 30, 90, -8, 5.2) // glabela e arco superciliar
      f = smin(f, sdCapsule(x, y, z, 30, 90, -8, 52, 85, -22, 5), 4)
      f = smin(f, sdCapsule(x, y, z, 0, 81, -7, 0, 63, 0.5, 5), 5) // ossos nasais
      f = smin(f, sdCapsule(x, y, z, 11.5, 77, -10, 15.5, 38, -6, 5.6), 5) // processo frontal da maxila
      f = smin(f, sdEllipsoid(x, y, z, 25, 41, -19, 17, 17, 15), 6) // corpo da maxila
      f = smin(f, sdCapsule(x, y, z, 16, 54.5, -9, 46, 53, -19, 4.4), 4) // rebordo infraorbitário
      f = smin(f, sdEllipsoid(x, y, z, 46, 49, -23, 11.5, 11, 10), 5) // osso zigomático
      f = smin(f, sdCapsule(x, y, z, 51, 56, -23, 52.5, 85, -24, 4.6), 4) // rebordo lateral da órbita
      f = smin(f, sdEllipsoid(x, y, z, 53, 68, -37, 5, 21, 17), 5) // parede lateral da órbita
      f = smin(f, sdCapsule(x, y, z, 52, 50, -29, 66, 51, -60, 4.0), 3) // arco zigomático
      f = smin(f, sdCapsule(x, y, z, 66, 51, -60, 62, 53, -88, 4.2), 3)
      f = smin(f, sdEllipsoid(x, y, z, 0, 23, -9, 18, 9, 9.5), 5) // pré-maxila, sob o nariz
      f = smin(f, sdEllipsoid(x, y, z, 0, 54, -52, 26, 20, 28), 8) // esfenoide: liga face e base
      f = smin(f, sdEllipsoid(x, y, z, 30, 62, -54, 22, 26, 24), 8) // asa maior, fundo da fossa temporal
      // Maxila alveolar e palato, no referencial da arcada.
      const ya = y * COS_T + z * SIN_T
      const za = -y * SIN_T + z * COS_T
      if (ya < 46 && za > -78) {
        let a = sdSockets(sockets, x, ya, za)
        a = smin(a, sdEllipsoid(x, ya, za, 0, 22, -31, 25, 7.5, 29), 4) // palato duro
        a = smin(a, sdEllipsoid(x, ya, za, 23, 27, -38, 10.5, 12, 21), 5) // túber e base do processo alveolar
        f = smin(f, a, 5)
      }
      d = smin(d, f, 7)
      // Cavidades: órbitas e abertura piriforme.
      d = smax(d, -sdEllipsoid(x, y, z, 33, 70, -22, 17.5, 16, 31), 3.5)
      d = smax(d, -smin(sdEllipsoid(x, y, z, 0, 39, -6, 12.5, 12.5, 24), sdEllipsoid(x, y, z, 0, 50, -6, 8, 10.5, 22), 5), 2.5)
    }
    return d
  }
}

/* --- Mandíbula (no referencial da arcada, boca fechada) --------------------- */

/** Linha do corpo da mandíbula: [x, z], da sínfise ao ângulo. */
export const MANDIBLE_BODY: ReadonlyArray<readonly [number, number]> = [
  [0, -8.5], [9, -10.5], [17, -15.5], [23, -25], [28, -36], [33, -48], [38.5, -59], [44.5, -69]
]

/** Contorno do ramo, visto de lado: [z, y]. Do gônio sobe ao côndilo, desce na incisura e sobe ao coronoide. */
export const RAMUS: ReadonlyArray<readonly [number, number]> = [
  [-70, -24], [-74, -20], [-77, -10], [-81, 2], [-85, 14], [-88.5, 24], [-91.5, 31], [-91, 36.5], [-88, 39], [-85, 37.5],
  [-82.5, 31], [-79, 25.5], [-74, 23], [-69, 24.5], [-64.5, 29], [-61, 34.5], [-58.5, 38.5], [-56.5, 36], [-55, 29],
  [-53.5, 20], [-52, 10], [-50.5, 0], [-49, -9], [-50, -16], [-58, -21]
]

/** Borda inferior da mandíbula: do mento (y −43) ao gônio (y −22), em função de z. */
export const lowerBorder = (z: number): number => -43 + 21 * clamp((-4 - z) / 66, 0, 1)

export function makeMandibleSdf(layout: readonly ToothPlacement[]): Sdf {
  const sockets = socketsFor(layout, 'lower')
  return function sdMandible(px, y, z) {
    const x = Math.abs(px)
    let d = sdSockets(sockets, x, y, z)
    let body = 1e9
    for (let i = 0; i < MANDIBLE_BODY.length - 1; i++) {
      const a = MANDIBLE_BODY[i]!
      const b = MANDIBLE_BODY[i + 1]!
      body = Math.min(body, sdOvalSegment(x, y, z, a[0], lowerBorder(a[1]) + 9.5, a[1], b[0], lowerBorder(b[1]) + 9.5, b[1], 6.2, 9.5))
    }
    d = smin(d, body, 5)
    d = smin(d, sdEllipsoid(x, y, z, 0, -35.5, -7, 11, 8, 6.5), 5) // protuberância mentual
    if (z < -40 && x > 28) {
      // Ramo: contorno lateral extrudado, mais fino que o corpo.
      const plane = 47.5 + 0.045 * (y + 22)
      const wx = sdPolygon(z, y, RAMUS) + 1.2
      const wy = Math.abs(x - plane) - 0.9
      const ramus = Math.min(Math.max(wx, wy), 0) + Math.hypot(Math.max(wx, 0), Math.max(wy, 0)) - 2.6
      d = smin(d, ramus, 6)
      d = smin(d, sdOvalSegment(x, y, z, 37, -13, -55, 46, 10, -55, 3.2, 5), 5) // linha oblíqua, do corpo ao coronoide
      d = smin(d, sdEllipsoid(x, y, z, 50, 35.5, -88, 10, 5.2, 5.2), 3) // côndilo
    }
    return d
  }
}

export const SKULL_BOX: SdfBox = { x1: 78, y0: 6, y1: 172, z0: -194, z1: 10 }
export const MANDIBLE_BOX: SdfBox = { x1: 64, y0: -48, y1: 44, z0: -100, z1: 10 }

/** Passos de grade padrão, em mm. */
export const SKULL_STEP = 2.0
export const MANDIBLE_STEP = 1.6

export function buildSkullMesh(layout: readonly ToothPlacement[], h = SKULL_STEP): Mesh {
  return surfaceNets(makeSkullSdf(layout), SKULL_BOX, h)
}

export function buildMandibleMesh(layout: readonly ToothPlacement[], h = MANDIBLE_STEP): Mesh {
  return surfaceNets(makeMandibleSdf(layout), MANDIBLE_BOX, h)
}
