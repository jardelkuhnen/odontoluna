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
