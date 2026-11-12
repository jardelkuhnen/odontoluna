/**
 * Malhas triangulares indexadas da vista 3D do odontograma. Unidade: milímetro.
 * Funções puras, sem DOM nem WebGL. As malhas de dente, osso e camadas são
 * sólidos fechados com os triângulos voltados para fora: o corte por stencil
 * (O3D-09) conta faces da frente e de trás e depende disso.
 */
import type { Vec3 } from '~/utils/odontogram3d/math'

export interface Mesh {
  /** x, y, z de cada vértice, em sequência. */
  positions: Float32Array
  /** Três índices por triângulo; sentido anti-horário visto de fora. */
  indices: Uint32Array
  /** Normal unitária por vértice, suavizada entre os triângulos vizinhos. */
  normals: Float32Array
}

/** Volume assinado do sólido (mm³): positivo quando os triângulos apontam para fora. */
export function signedVolume(positions: ArrayLike<number>, indices: ArrayLike<number>): number {
  let sixVolumes = 0
  for (let k = 0; k < indices.length; k += 3) {
    const a = indices[k]! * 3
    const b = indices[k + 1]! * 3
    const c = indices[k + 2]! * 3
    sixVolumes += positions[a]! * (positions[b + 1]! * positions[c + 2]! - positions[b + 2]! * positions[c + 1]!)
      - positions[a + 1]! * (positions[b]! * positions[c + 2]! - positions[b + 2]! * positions[c]!)
      + positions[a + 2]! * (positions[b]! * positions[c + 1]! - positions[b + 1]! * positions[c]!)
  }
  return sixVolumes / 6
}

/** Normais por vértice: soma das normais de face (ponderadas pela área), normalizadas. */
export function computeNormals(positions: ArrayLike<number>, indices: ArrayLike<number>): Float32Array {
  const n = new Float32Array(positions.length)
  for (let k = 0; k < indices.length; k += 3) {
    const a = indices[k]! * 3
    const b = indices[k + 1]! * 3
    const c = indices[k + 2]! * 3
    const ux = positions[b]! - positions[a]!
    const uy = positions[b + 1]! - positions[a + 1]!
    const uz = positions[b + 2]! - positions[a + 2]!
    const vx = positions[c]! - positions[a]!
    const vy = positions[c + 1]! - positions[a + 1]!
    const vz = positions[c + 2]! - positions[a + 2]!
    const nx = uy * vz - uz * vy
    const ny = uz * vx - ux * vz
    const nz = ux * vy - uy * vx
    for (const v of [a, b, c]) {
      n[v] = n[v]! + nx
      n[v + 1] = n[v + 1]! + ny
      n[v + 2] = n[v + 2]! + nz
    }
  }
  for (let k = 0; k < n.length; k += 3) {
    const l = Math.hypot(n[k]!, n[k + 1]!, n[k + 2]!) || 1
    n[k] = n[k]! / l
    n[k + 1] = n[k + 1]! / l
    n[k + 2] = n[k + 2]! / l
  }
  return n
}

/**
 * Orienta os triângulos para fora (volume assinado positivo) e calcula as
 * normais. Se precisar virar, **troca os índices no próprio array recebido**.
 */
export function finishMesh(positions: Float32Array, indices: Uint32Array): Mesh {
  if (signedVolume(positions, indices) < 0) {
    for (let k = 0; k < indices.length; k += 3) {
      const t = indices[k + 1]!
      indices[k + 1] = indices[k + 2]!
      indices[k + 2] = t
    }
  }
  return { positions, indices, normals: computeNormals(positions, indices) }
}

/** Cópia da malha com cada vértice passado por `fn(x, y, z, nx, ny, nz)`. */
export function mapMesh(
  mesh: Mesh,
  fn: (x: number, y: number, z: number, nx: number, ny: number, nz: number) => Vec3
): Mesh {
  const p = new Float32Array(mesh.positions.length)
  for (let k = 0; k < p.length; k += 3) {
    const q = fn(
      mesh.positions[k]!, mesh.positions[k + 1]!, mesh.positions[k + 2]!,
      mesh.normals[k]!, mesh.normals[k + 1]!, mesh.normals[k + 2]!
    )
    p[k] = q[0]
    p[k + 1] = q[1]
    p[k + 2] = q[2]
  }
  return finishMesh(p, new Uint32Array(mesh.indices))
}

/** Junta malhas já orientadas numa só. Recalcula as normais sem refazer o teste de volume. */
export function mergeMeshes(list: Mesh[]): Mesh {
  const b = new MeshBuilder()
  for (const m of list) b.append(m)
  const positions = new Float32Array(b.p)
  const indices = new Uint32Array(b.i)
  return { positions, indices, normals: computeNormals(positions, indices) }
}

/** Monta uma malha vértice a vértice, ou por anéis empilhados. */
export class MeshBuilder {
  readonly p: number[] = []
  readonly i: number[] = []

  vertex(x: number, y: number, z: number): number {
    this.p.push(x, y, z)
    return this.p.length / 3 - 1
  }

  tri(a: number, b: number, c: number): void {
    this.i.push(a, b, c)
  }

  quad(a: number, b: number, c: number, d: number): void {
    this.i.push(a, b, c, a, c, d)
  }

  /**
   * Empilha anéis (todos com o mesmo número de pontos) e fecha as pontas com
   * leques que saem de `bottom` e de `top`.
   */
  rings(rings: Vec3[][], bottom: Vec3, top: Vec3): this {
    const n = rings[0]!.length
    const idx = rings.map(r => r.map(pt => this.vertex(pt[0], pt[1], pt[2])))
    for (let r = 0; r < idx.length - 1; r++) {
      for (let j = 0; j < n; j++) {
        const k = (j + 1) % n
        this.quad(idx[r]![j]!, idx[r]![k]!, idx[r + 1]![k]!, idx[r + 1]![j]!)
      }
    }
    const b = this.vertex(bottom[0], bottom[1], bottom[2])
    const t = this.vertex(top[0], top[1], top[2])
    const first = idx[0]!
    const last = idx[idx.length - 1]!
    for (let j = 0; j < n; j++) {
      const k = (j + 1) % n
      this.tri(b, first[k]!, first[j]!)
      this.tri(t, last[j]!, last[k]!)
    }
    return this
  }

  append(mesh: Mesh): this {
    const base = this.p.length / 3
    for (let k = 0; k < mesh.positions.length; k++) this.p.push(mesh.positions[k]!)
    for (let k = 0; k < mesh.indices.length; k++) this.i.push(mesh.indices[k]! + base)
    return this
  }

  build(): Mesh {
    return finishMesh(new Float32Array(this.p), new Uint32Array(this.i))
  }
}
