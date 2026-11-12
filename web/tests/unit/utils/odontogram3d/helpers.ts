/**
 * Apoio dos testes de geometria da vista 3D (não é teste: o Vitest só roda
 * `*.test.ts`). Sólidos de exemplo e a verificação de malha fechada.
 */
import type { Mesh } from '~/utils/odontogram3d/mesh'

/**
 * Malha fechada e bem orientada: cada aresta dirigida a→b aparece uma vez e
 * a oposta b→a também. Isso garante que toda aresta tem exatamente dois
 * triângulos e que eles concordam no sentido (superfície orientável).
 * Vale para malhas com vértices compartilhados, sem soldar por posição.
 */
export function isClosed(mesh: Pick<Mesh, 'indices'>): boolean {
  const directed = new Map<string, number>()
  const { indices } = mesh
  for (let k = 0; k < indices.length; k += 3) {
    for (let e = 0; e < 3; e++) {
      const a = indices[k + e]!
      const b = indices[k + (e + 1) % 3]!
      const key = `${a}>${b}`
      directed.set(key, (directed.get(key) ?? 0) + 1)
    }
  }
  if (directed.size === 0) return false
  for (const [key, count] of directed) {
    const [a, b] = key.split('>')
    if (count !== 1 || directed.get(`${b}>${a}`) !== 1) return false
  }
  return true
}

/** Faces do cubo como quadriláteros (a, b, c, d), com normal para fora. */
export const CUBE_FACES = [
  [1, 3, 7, 5], // +X
  [0, 4, 6, 2], // -X
  [2, 6, 7, 3], // +Y
  [0, 1, 5, 4], // -Y
  [4, 5, 7, 6], // +Z
  [0, 2, 3, 1] // -Z
] as const

/** Vértice `i` do cubo: bit 0 = x, bit 1 = y, bit 2 = z (0 → -h, 1 → +h). */
export function cubePositions(h: number): Float32Array {
  const p: number[] = []
  for (let i = 0; i < 8; i++) p.push(i & 1 ? h : -h, i & 2 ? h : -h, i & 4 ? h : -h)
  return new Float32Array(p)
}

/** Índices do cubo; com `inward`, o sentido de cada triângulo é invertido. */
export function cubeIndices(inward = false): Uint32Array {
  const idx: number[] = []
  for (const [a, b, c, d] of CUBE_FACES) {
    if (inward) idx.push(a, c, b, a, d, c)
    else idx.push(a, b, c, a, c, d)
  }
  return new Uint32Array(idx)
}

/**
 * Arestas irregulares de uma malha: de borda (só um sentido, sem a oposta) e
 * não-variedade (mesmo sentido usado por mais de um triângulo). Malha fechada
 * e bem orientada tem zero das duas; `isClosed` vale só para esse caso.
 * A aresta não-variedade é contada uma vez, nos dois sentidos.
 */
export function edgeStats(mesh: Pick<Mesh, 'indices'>): { boundary: number, nonManifold: number } {
  const directed = new Map<string, number>()
  const { indices } = mesh
  for (let k = 0; k < indices.length; k += 3) {
    for (let e = 0; e < 3; e++) {
      const key = `${indices[k + e]!}>${indices[k + (e + 1) % 3]!}`
      directed.set(key, (directed.get(key) ?? 0) + 1)
    }
  }
  let boundary = 0
  const nonManifoldEdges = new Set<string>()
  for (const [key, count] of directed) {
    const [a, b] = key.split('>') as [string, string]
    if (count > 1) nonManifoldEdges.add(Number(a) < Number(b) ? `${a}-${b}` : `${b}-${a}`)
    if (!directed.has(`${b}>${a}`)) boundary++
  }
  return { boundary, nonManifold: nonManifoldEdges.size }
}

/** Todo vértice tem o espelho em X (mesmo y, z), dentro de `tol`. */
export function isMirrorSymmetricInX(mesh: Pick<Mesh, 'positions'>, tol = 1e-3): boolean {
  const q = (v: number): number => Math.round(v / tol)
  const seen = new Set<string>()
  const p = mesh.positions
  for (let k = 0; k < p.length; k += 3) seen.add(`${q(p[k]!)},${q(p[k + 1]!)},${q(p[k + 2]!)}`)
  for (let k = 0; k < p.length; k += 3) {
    if (!seen.has(`${q(-p[k]!)},${q(p[k + 1]!)},${q(p[k + 2]!)}`)) return false
  }
  return true
}
