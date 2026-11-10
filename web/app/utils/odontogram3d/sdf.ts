/**
 * Campos de distância assinada (SDF) e extração de malha por "surface nets".
 * Distância negativa dentro, positiva fora, em milímetros. Funções puras, sem
 * DOM nem WebGL; o osso (`bone.ts`) é montado com estas primitivas.
 */
import { clamp } from '~/utils/odontogram3d/math'
import { finishMesh } from '~/utils/odontogram3d/mesh'
import type { Mesh } from '~/utils/odontogram3d/mesh'

export type Sdf = (x: number, y: number, z: number) => number

/** União suave: como `min`, com concordância de raio `k`. */
export const smin = (a: number, b: number, k: number): number => {
  const h = Math.max(k - Math.abs(a - b), 0) / k
  return Math.min(a, b) - h * h * k * 0.25
}

/** Interseção suave (e, com o sinal trocado, subtração suave). */
export const smax = (a: number, b: number, k: number): number => -smin(-a, -b, k)

/** Elipsoide centrado em (cx, cy, cz), com semieixos (rx, ry, rz). Distância aproximada. */
export function sdEllipsoid(
  x: number, y: number, z: number,
  cx: number, cy: number, cz: number,
  rx: number, ry: number, rz: number
): number {
  const px = x - cx
  const py = y - cy
  const pz = z - cz
  const k0 = Math.hypot(px / rx, py / ry, pz / rz)
  if (k0 < 1e-6) return -Math.min(rx, ry, rz)
  const k1 = Math.hypot(px / (rx * rx), py / (ry * ry), pz / (rz * rz))
  return k0 * (k0 - 1) / k1
}

/** Cápsula do ponto a ao ponto b, com raio r. */
export function sdCapsule(
  x: number, y: number, z: number,
  ax: number, ay: number, az: number,
  bx: number, by: number, bz: number,
  r: number
): number {
  const pax = x - ax
  const pay = y - ay
  const paz = z - az
  const bax = bx - ax
  const bay = by - ay
  const baz = bz - az
  const h = clamp((pax * bax + pay * bay + paz * baz) / (bax * bax + bay * bay + baz * baz), 0, 1)
  return Math.hypot(pax - bax * h, pay - bay * h, paz - baz * h) - r
}

/** Cápsula de seção elíptica: raio `rh` na horizontal (XZ) e `rv` na vertical (Y). */
export function sdOvalSegment(
  x: number, y: number, z: number,
  ax: number, ay: number, az: number,
  bx: number, by: number, bz: number,
  rh: number, rv: number
): number {
  const pax = x - ax
  const pay = y - ay
  const paz = z - az
  const bax = bx - ax
  const bay = by - ay
  const baz = bz - az
  const h = clamp((pax * bax + pay * bay + paz * baz) / (bax * bax + bay * bay + baz * baz), 0, 1)
  const vx = pax - bax * h
  const vy = pay - bay * h
  const vz = paz - baz * h
  const k = Math.hypot(Math.hypot(vx, vz) / rh, vy / rv)
  return (k - 1) * Math.min(rh, rv)
}

/** Distância assinada a um polígono 2D (pontos [u, v]); negativa dentro. */
export function sdPolygon(u: number, v: number, pts: ReadonlyArray<readonly [number, number]>): number {
  let d = Infinity
  let inside = false
  for (let i = 0, j = pts.length - 1; i < pts.length; j = i++) {
    const pi = pts[i]!
    const pj = pts[j]!
    const ex = pj[0] - pi[0]
    const ey = pj[1] - pi[1]
    const wx = u - pi[0]
    const wy = v - pi[1]
    const t = clamp((wx * ex + wy * ey) / (ex * ex + ey * ey), 0, 1)
    const bx = wx - ex * t
    const by = wy - ey * t
    d = Math.min(d, bx * bx + by * by)
    if ((pi[1] > v) !== (pj[1] > v) && u < pi[0] + (ex * (v - pi[1])) / ey) inside = !inside
  }
  return (inside ? -1 : 1) * Math.sqrt(d)
}

/** Caixa de amostragem: X de 0 a `x1` (o resto vem do espelho), Y e Z entre os limites. */
export interface SdfBox {
  x1: number
  y0: number
  y1: number
  z0: number
  z1: number
}

/** Arestas do cubo da célula, por pares de cantos (bit 0: x, bit 1: y, bit 2: z). */
const EDGES: ReadonlyArray<readonly [number, number]> = [
  [0, 1], [2, 3], [4, 5], [6, 7], [0, 2], [1, 3], [4, 6], [5, 7], [0, 4], [1, 5], [2, 6], [3, 7]
]

/** Passo, em mm, do gradiente que dá as normais. */
const NORMAL_EPS = 0.7

/**
 * Malha do nível zero de `sdf` numa grade de passo `h`. Aproveita a simetria
 * em X: amostra só x ≥ 0 (com uma camada de células centrada em x = 0, cujos
 * vértices caem no plano de simetria) e espelha. Normais pelo gradiente do
 * campo, para sombreado liso mesmo com a grade grossa.
 */
export function surfaceNets(sdf: Sdf, box: SdfBox, h: number): Mesh {
  const nx = Math.ceil(box.x1 / h + 0.5)
  const ny = Math.ceil((box.y1 - box.y0) / h)
  const nz = Math.ceil((box.z1 - box.z0) / h)
  const sx = nx + 1
  const sy = ny + 1
  const sz = nz + 1
  const val = new Float32Array(sx * sy * sz)
  for (let k = 0, n = 0; k < sz; k++) {
    const z = box.z0 + k * h
    for (let j = 0; j < sy; j++) {
      const y = box.y0 + j * h
      for (let i = 0; i < sx; i++, n++) val[n] = sdf((i - 0.5) * h, y, z)
    }
  }
  const cellIndex = new Int32Array(nx * ny * nz).fill(-1)
  const pos: number[] = []
  const corner = new Float32Array(8)
  for (let k = 0; k < nz; k++) {
    for (let j = 0; j < ny; j++) {
      for (let i = 0; i < nx; i++) {
        let mask = 0
        for (let c = 0; c < 8; c++) {
          const v = val[(i + (c & 1)) + sx * ((j + ((c >> 1) & 1)) + sy * (k + ((c >> 2) & 1)))]!
          corner[c] = v
          if (v < 0) mask |= 1 << c
        }
        if (mask === 0 || mask === 255) continue
        let ex = 0
        let ey = 0
        let ez = 0
        let count = 0
        for (const [a, b] of EDGES) {
          const ca = corner[a]!
          const cb = corner[b]!
          if ((ca < 0) === (cb < 0)) continue
          const t = ca / (ca - cb)
          ex += (a & 1) + ((b & 1) - (a & 1)) * t
          ey += ((a >> 1) & 1) + (((b >> 1) & 1) - ((a >> 1) & 1)) * t
          ez += ((a >> 2) & 1) + (((b >> 2) & 1) - ((a >> 2) & 1)) * t
          count++
        }
        cellIndex[i + nx * (j + ny * k)] = pos.length / 3
        pos.push((i - 0.5 + ex / count) * h, box.y0 + (j + ey / count) * h, box.z0 + (k + ez / count) * h)
      }
    }
  }
  const idx: number[] = []
  const cellAt = (i: number, j: number, k: number): number => cellIndex[i + nx * (j + ny * k)]!
  for (let k = 0; k < nz; k++) {
    for (let j = 0; j < ny; j++) {
      for (let i = 0; i < nx; i++) {
        const v0 = val[i + sx * (j + sy * k)]!
        // Aresta em X (entre as células vizinhas em Y e Z).
        if (j > 0 && k > 0 && (v0 < 0) !== (val[i + 1 + sx * (j + sy * k)]! < 0)) {
          const a = cellAt(i, j - 1, k - 1)
          const b = cellAt(i, j, k - 1)
          const c = cellAt(i, j, k)
          const e = cellAt(i, j - 1, k)
          if (v0 < 0) idx.push(a, b, c, a, c, e)
          else idx.push(a, c, b, a, e, c)
        }
        // Aresta em Y.
        if (i > 0 && k > 0 && (v0 < 0) !== (val[i + sx * (j + 1 + sy * k)]! < 0)) {
          const a = cellAt(i - 1, j, k - 1)
          const b = cellAt(i, j, k - 1)
          const c = cellAt(i, j, k)
          const e = cellAt(i - 1, j, k)
          if (v0 < 0) idx.push(a, c, b, a, e, c)
          else idx.push(a, b, c, a, c, e)
        }
        // Aresta em Z.
        if (i > 0 && j > 0 && (v0 < 0) !== (val[i + sx * (j + sy * (k + 1))]! < 0)) {
          const a = cellAt(i - 1, j - 1, k)
          const b = cellAt(i, j - 1, k)
          const c = cellAt(i, j, k)
          const e = cellAt(i - 1, j, k)
          if (v0 < 0) idx.push(a, b, c, a, c, e)
          else idx.push(a, c, b, a, e, c)
        }
      }
    }
  }
  // Espelha: vértices no plano de simetria são compartilhados.
  const half = pos.length / 3
  const mirror = new Int32Array(half)
  const positions = pos.slice()
  for (let v = 0; v < half; v++) {
    if (Math.abs(pos[v * 3]!) < h * 1e-3) {
      positions[v * 3] = 0
      mirror[v] = v
    } else {
      mirror[v] = positions.length / 3
      positions.push(-pos[v * 3]!, pos[v * 3 + 1]!, pos[v * 3 + 2]!)
    }
  }
  const indices = new Uint32Array(idx.length * 2)
  indices.set(idx)
  for (let t = 0; t < idx.length; t += 3) {
    indices[idx.length + t] = mirror[idx[t]!]!
    indices[idx.length + t + 1] = mirror[idx[t + 2]!]!
    indices[idx.length + t + 2] = mirror[idx[t + 1]!]!
  }
  const P = new Float32Array(positions)
  const N = new Float32Array(P.length)
  const e = NORMAL_EPS
  for (let v = 0; v < P.length; v += 3) {
    const x = P[v]!
    const y = P[v + 1]!
    const z = P[v + 2]!
    const gx = sdf(x + e, y, z) - sdf(x - e, y, z)
    const gy = sdf(x, y + e, z) - sdf(x, y - e, z)
    const gz = sdf(x, y, z + e) - sdf(x, y, z - e)
    const l = Math.hypot(gx, gy, gz) || 1
    N[v] = gx / l
    N[v + 1] = gy / l
    N[v + 2] = gz / l
  }
  // Confere a orientação pelo volume e inverte tudo se preciso.
  const fixed = finishMesh(P, indices)
  return { positions: P, indices: fixed.indices, normals: N }
}
