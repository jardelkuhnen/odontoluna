import { describe, expect, it } from 'vitest'
import { DEG, M4, V3, clamp, mix, smoothstep } from '~/utils/odontogram3d/math'
import type { Vec3 } from '~/utils/odontogram3d/math'

function expectVec(actual: ArrayLike<number>, expected: number[], digits = 5) {
  expect(actual).toHaveLength(expected.length)
  expected.forEach((v, i) => expect(actual[i]).toBeCloseTo(v, digits))
}

/** Aplica uma matriz 3×3 por colunas a um vetor. */
function apply3(n: Float32Array, v: Vec3): number[] {
  return [
    n[0]! * v[0] + n[3]! * v[1] + n[6]! * v[2],
    n[1]! * v[0] + n[4]! * v[1] + n[7]! * v[2],
    n[2]! * v[0] + n[5]! * v[1] + n[8]! * v[2]
  ]
}

describe('escalares', () => {
  it('DEG converte graus em radianos', () => {
    expect(180 * DEG).toBeCloseTo(Math.PI, 10)
  })

  it.each([
    [5, 0, 10, 5],
    [-1, 0, 10, 0],
    [11, 0, 10, 10],
    [0, 0, 10, 0],
    [10, 0, 10, 10]
  ])('clamp(%d, %d, %d) = %d', (v, a, b, expected) => {
    expect(clamp(v, a, b)).toBe(expected)
  })

  it.each([
    [0, 10, 0, 0],
    [0, 10, 1, 10],
    [0, 10, 0.5, 5],
    [2, 4, 0.25, 2.5],
    [10, 0, 0.25, 7.5]
  ])('mix(%d, %d, %d) = %d', (a, b, t, expected) => {
    expect(mix(a, b, t)).toBeCloseTo(expected, 10)
  })

  it.each([
    [0, 1, -1, 0],
    [0, 1, 0, 0],
    [0, 1, 0.5, 0.5],
    [0, 1, 1, 1],
    [0, 1, 2, 1],
    [0, 1, 0.25, 0.15625],
    [2, 6, 3, 0.15625]
  ])('smoothstep(%d, %d, %d) = %d', (a, b, x, expected) => {
    expect(smoothstep(a, b, x)).toBeCloseTo(expected, 10)
  })
})

describe('V3', () => {
  const a: Vec3 = [1, 2, 3]
  const b: Vec3 = [4, -5, 6]

  it('soma, subtrai e escala', () => {
    expect(V3.add(a, b)).toEqual([5, -3, 9])
    expect(V3.sub(a, b)).toEqual([-3, 7, -3])
    expect(V3.scale(a, -2)).toEqual([-2, -4, -6])
  })

  it('produto escalar e vetorial', () => {
    expect(V3.dot(a, b)).toBe(12)
    expect(V3.cross(a, b)).toEqual([27, 6, -13])
    expect(V3.cross([1, 0, 0], [0, 1, 0])).toEqual([0, 0, 1])
    expect(V3.cross([0, 1, 0], [1, 0, 0])).toEqual([0, 0, -1])
  })

  it('o produto vetorial é perpendicular aos dois vetores', () => {
    const c = V3.cross(a, b)
    expect(V3.dot(c, a)).toBe(0)
    expect(V3.dot(c, b)).toBe(0)
  })

  it('comprimento e vetor unitário', () => {
    expect(V3.len([3, 4, 12])).toBe(13)
    expectVec(V3.norm([0, 3, 4]), [0, 0.6, 0.8], 10)
    expect(V3.len(V3.norm([7, -2, 9]))).toBeCloseTo(1, 10)
  })

  it('o vetor nulo não vira NaN', () => {
    expect(V3.norm([0, 0, 0])).toEqual([0, 0, 0])
  })

  it.each([
    [0, [1, 10, 20]],
    [1, [10, 4, 30]],
    [0.5, [5.5, 7, 25]],
    [-1, [-8, 16, 10]]
  ])('lerp com t = %d', (t, expected) => {
    expect(V3.lerp([1, 10, 20], [10, 4, 30], t)).toEqual(expected)
  })
})

describe('M4: construção', () => {
  it('ident é a identidade', () => {
    const m = M4.ident()
    expect(m).toHaveLength(16)
    expect(Array.from(m)).toEqual([1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1])
  })

  it('translate e scale', () => {
    expect(M4.point(M4.translate(1, 2, 3), [10, 20, 30])).toEqual([11, 22, 33])
    expect(M4.point(M4.scale(2, 3, 4), [1, 1, 1])).toEqual([2, 3, 4])
  })

  it('a rotação em X leva +Y para +Z', () => {
    expectVec(M4.point(M4.rotX(90 * DEG), [0, 1, 0]), [0, 0, 1])
    expectVec(M4.point(M4.rotX(90 * DEG), [0, 0, 1]), [0, -1, 0])
    expectVec(M4.point(M4.rotX(90 * DEG), [1, 0, 0]), [1, 0, 0])
  })

  it('a rotação em Y leva +Z para +X', () => {
    expectVec(M4.point(M4.rotY(90 * DEG), [0, 0, 1]), [1, 0, 0])
    expectVec(M4.point(M4.rotY(90 * DEG), [1, 0, 0]), [0, 0, -1])
    expectVec(M4.point(M4.rotY(90 * DEG), [0, 1, 0]), [0, 1, 0])
  })

  it('a rotação em Z leva +X para +Y', () => {
    expectVec(M4.point(M4.rotZ(90 * DEG), [1, 0, 0]), [0, 1, 0])
    expectVec(M4.point(M4.rotZ(90 * DEG), [0, 1, 0]), [-1, 0, 0])
    expectVec(M4.point(M4.rotZ(90 * DEG), [0, 0, 1]), [0, 0, 1])
  })

  it('basis põe os eixos nas colunas e a origem na última', () => {
    const m = M4.basis([0, 1, 0], [0, 0, 1], [1, 0, 0], [5, 6, 7])
    expectVec(M4.point(m, [1, 0, 0]), [5, 7, 7])
    expectVec(M4.point(m, [0, 1, 0]), [5, 6, 8])
    expectVec(M4.point(m, [0, 0, 1]), [6, 6, 7])
  })
})

describe('M4: produto', () => {
  it('mul aplica a matriz da direita primeiro', () => {
    const m = M4.mul(M4.translate(1, 2, 3), M4.scale(2, 2, 2))
    expect(M4.point(m, [1, 1, 1])).toEqual([3, 4, 5])
    const inverse = M4.mul(M4.scale(2, 2, 2), M4.translate(1, 2, 3))
    expect(M4.point(inverse, [1, 1, 1])).toEqual([4, 6, 8])
  })

  it('a identidade não muda nada', () => {
    const m = M4.mulAll(M4.translate(1, 2, 3), M4.rotX(0.5), M4.scale(2, 3, 4))
    expect(Array.from(M4.mul(M4.ident(), m))).toEqual(Array.from(m))
    expect(Array.from(M4.mul(m, M4.ident()))).toEqual(Array.from(m))
  })

  it('mulAll multiplica da esquerda para a direita', () => {
    const a = M4.translate(1, 0, 0)
    const b = M4.rotZ(90 * DEG)
    const c = M4.scale(2, 2, 2)
    expect(Array.from(M4.mulAll(a, b, c))).toEqual(Array.from(M4.mul(M4.mul(a, b), c)))
    expect(Array.from(M4.mulAll(a))).toEqual(Array.from(a))
    // c primeiro, depois b, depois a
    expectVec(M4.point(M4.mulAll(a, b, c), [1, 0, 0]), [1, 2, 0])
  })

  it('o produto é associativo e não comutativo', () => {
    const a = M4.translate(1, 2, 3)
    const b = M4.rotY(0.7)
    const c = M4.scale(1, 2, 3)
    expectVec(M4.mul(M4.mul(a, b), c), Array.from(M4.mul(a, M4.mul(b, c))))
    expect(Array.from(M4.mul(a, b))).not.toEqual(Array.from(M4.mul(b, a)))
  })
})

describe('M4: inversa', () => {
  const samples: Array<[string, Float32Array]> = [
    ['identidade', M4.ident()],
    ['translação', M4.translate(3, -4, 5)],
    ['composta', M4.mulAll(M4.translate(1, 2, 3), M4.rotX(0.7), M4.rotY(-0.4), M4.scale(2, 3, 0.5))],
    ['espelhada', M4.mulAll(M4.translate(10, 0, 5), M4.scale(-1, 1, 1), M4.rotZ(0.3))],
    ['perspectiva', M4.perspective(50 * DEG, 1.6, 1, 500)],
    ['câmera', M4.lookAt([30, 40, 80], [0, 5, 0], [0, 1, 0])]
  ]

  it.each(samples)('inversa × matriz dá a identidade (%s)', (_, m) => {
    const id = Array.from(M4.ident())
    expectVec(M4.mul(M4.invert(m), m), id, 4)
    expectVec(M4.mul(m, M4.invert(m)), id, 4)
  })

  it('desfaz a transformação de um ponto', () => {
    const m = M4.mulAll(M4.translate(1, 2, 3), M4.rotX(0.7), M4.scale(2, 3, 0.5))
    expectVec(M4.point(M4.invert(m), M4.point(m, [4, -5, 6])), [4, -5, 6], 4)
  })

  it('matriz singular não dá erro nem NaN', () => {
    const inv = M4.invert(new Float32Array(16))
    expect(Array.from(inv).every(Number.isFinite)).toBe(true)
  })
})

describe('M4: pontos, direções e projeção', () => {
  it('point aplica a translação e dir não', () => {
    const m = M4.mul(M4.translate(10, 20, 30), M4.scale(2, 2, 2))
    expect(M4.point(m, [1, 1, 1])).toEqual([12, 22, 32])
    expect(M4.dir(m, [1, 1, 1])).toEqual([2, 2, 2])
  })

  it('point e dir usam as três colunas na ordem certa', () => {
    const m = M4.basis([1, 2, 3], [4, 5, 6], [7, 8, 9], [10, 11, 12])
    expect(M4.point(m, [2, 3, 5])).toEqual([2 + 12 + 35 + 10, 4 + 15 + 40 + 11, 6 + 18 + 45 + 12])
    expect(M4.dir(m, [2, 3, 5])).toEqual([2 + 12 + 35, 4 + 15 + 40, 6 + 18 + 45])
  })

  it('lookAt leva o olho para a origem e o alvo para -Z', () => {
    const m = M4.lookAt([0, 0, 5], [0, 0, 0], [0, 1, 0])
    expectVec(M4.point(m, [0, 0, 5]), [0, 0, 0])
    expectVec(M4.point(m, [0, 0, 0]), [0, 0, -5])
    expectVec(M4.point(m, [1, 0, 0]), [1, 0, -5])
    expectVec(M4.point(m, [0, 1, 0]), [0, 1, -5])
  })

  it('lookAt com o olho fora dos eixos leva o olho à origem e o alvo a -Z', () => {
    const eye: Vec3 = [3, 4, 12]
    const target: Vec3 = [1, -2, 2]
    const m = M4.lookAt(eye, target, [0, 1, 0])
    expectVec(M4.point(m, eye), [0, 0, 0])
    expectVec(M4.point(m, target), [0, 0, -V3.len(V3.sub(eye, target))])
    // os eixos da câmera são ortonormais
    for (let a = 0; a < 3; a++) {
      for (let b = 0; b < 3; b++) {
        const dot = m[a]! * m[b]! + m[a + 4]! * m[b + 4]! + m[a + 8]! * m[b + 8]!
        expect(dot).toBeCloseTo(a === b ? 1 : 0, 5)
      }
    }
  })

  it('lookAt de lado: o que está atrás do alvo fica à direita da câmera', () => {
    const m = M4.lookAt([5, 0, 0], [0, 0, 0], [0, 1, 0])
    expectVec(M4.point(m, [0, 0, 0]), [0, 0, -5])
    expectVec(M4.point(m, [0, 0, -1]), [1, 0, -5])
    expectVec(M4.point(m, [-1, 0, 0]), [0, 0, -6])
  })

  it('perspective leva o plano próximo a -1 e o distante a +1', () => {
    const m = M4.perspective(90 * DEG, 2, 1, 100)
    expect(m[0]).toBeCloseTo(0.5, 6)
    expect(m[5]).toBeCloseTo(1, 6)
    expect(m[11]).toBe(-1)
    const near = M4.project(m, [0, 0, -1])
    expect(near[2] / near[3]).toBeCloseTo(-1, 5)
    const far = M4.project(m, [0, 0, -100])
    expect(far[2] / far[3]).toBeCloseTo(1, 4)
    expect(far[3]).toBeCloseTo(100, 4)
  })

  it('perspective com outro campo de visão e plano próximo', () => {
    const m = M4.perspective(60 * DEG, 1.5, 2, 50)
    expect(m[0]).toBeCloseTo(1 / Math.tan(30 * DEG) / 1.5, 5)
    expect(m[5]).toBeCloseTo(1 / Math.tan(30 * DEG), 5)
    const near = M4.project(m, [0, 0, -2])
    expect(near[2] / near[3]).toBeCloseTo(-1, 5)
    const far = M4.project(m, [0, 0, -50])
    expect(far[2] / far[3]).toBeCloseTo(1, 5)
    // um ponto na borda vertical do campo de visão cai em y = ±1
    const edge = M4.project(m, [0, 10 * Math.tan(30 * DEG), -10])
    expect(edge[1] / edge[3]).toBeCloseTo(1, 5)
  })

  it('project devolve x, y, z e w de clip space', () => {
    const m = M4.basis([1, 2, 3], [4, 5, 6], [7, 8, 9], [10, 11, 12])
    m[3] = 0.5
    m[7] = 0.25
    m[11] = 0.125
    m[15] = 2
    expect(M4.project(m, [2, 3, 5])).toEqual([2 + 12 + 35 + 10, 4 + 15 + 40 + 11, 6 + 18 + 45 + 12, 2 * 0.5 + 3 * 0.25 + 5 * 0.125 + 2])
  })
})

describe('M4: normais', () => {
  it('matriz singular dá normais finitas (divisão protegida)', () => {
    const n = M4.normal3(M4.scale(1, 1, 0))
    expect(n).toHaveLength(9)
    expect(Array.from(n).every(Number.isFinite)).toBe(true)
    expect(Array.from(M4.normal3(new Float32Array(16))).every(Number.isFinite)).toBe(true)
  })

  it('escala não uniforme usa a inversa transposta', () => {
    expectVec(apply3(M4.normal3(M4.scale(2, 1, 1)), [1, 1, 0]), [0.5, 1, 0])
    expectVec(apply3(M4.normal3(M4.scale(1, 4, 1)), [0, 1, 1]), [0, 0.25, 1])
    expectVec(apply3(M4.normal3(M4.scale(1, 1, 5)), [1, 0, 1]), [1, 0, 0.2])
  })

  it('rotação mantém a normal igual à direção rotacionada', () => {
    const m = M4.rotZ(90 * DEG)
    expectVec(apply3(M4.normal3(m), [1, 0, 0]), [0, 1, 0])
    const r = M4.mulAll(M4.rotX(0.4), M4.rotY(0.9))
    expectVec(apply3(M4.normal3(r), [0.3, 0.5, 0.8]), Array.from(M4.dir(r, [0.3, 0.5, 0.8])))
  })

  it('matriz espelhada vira a normal junto com a superfície', () => {
    expectVec(apply3(M4.normal3(M4.scale(-1, 1, 1)), [1, 0, 0]), [-1, 0, 0])
    expectVec(apply3(M4.normal3(M4.scale(-1, 1, 1)), [0, 1, 0]), [0, 1, 0])
  })

  it('a translação não afeta o bloco de normais', () => {
    expectVec(M4.normal3(M4.translate(9, 8, 7)), [1, 0, 0, 0, 1, 0, 0, 0, 1])
  })

  it('usa os nove elementos na ordem certa para uma matriz geral', () => {
    const m = M4.basis([1, 2, 0], [0, 1, 3], [4, 0, 1], [0, 0, 0])
    const n = M4.normal3(m)
    // inversa transposta de M: colunas de n = cofatores / det
    const det = V3.dot([1, 2, 0], V3.cross([0, 1, 3], [4, 0, 1]))
    expectVec(n, [
      ...V3.scale(V3.cross([0, 1, 3], [4, 0, 1]), 1 / det),
      ...V3.scale(V3.cross([4, 0, 1], [1, 2, 0]), 1 / det),
      ...V3.scale(V3.cross([1, 2, 0], [0, 1, 3]), 1 / det)
    ])
  })

  it('det3 tem sinal negativo quando a matriz espelha', () => {
    expect(M4.det3(M4.ident())).toBe(1)
    expect(M4.det3(M4.scale(-1, 1, 1))).toBe(-1)
    expect(M4.det3(M4.scale(2, 3, 4))).toBe(24)
    expect(M4.det3(M4.translate(5, 6, 7))).toBe(1)
    expect(M4.det3(M4.mul(M4.rotX(1), M4.scale(1, 1, -1)))).toBeCloseTo(-1, 6)
  })

  it('det3 de uma matriz geral', () => {
    const m = M4.basis([1, 2, 0], [0, 1, 3], [4, 0, 1], [0, 0, 0])
    expect(M4.det3(m)).toBeCloseTo(V3.dot([1, 2, 0], V3.cross([0, 1, 3], [4, 0, 1])), 6)
  })
})

/** Matriz densa (nenhum elemento nulo), como as que o mock nunca monta mas a álgebra tem de aguentar. */
const DENSE = new Float32Array([2, -3, 1, 0.5, 0.5, 4, -2, 0.25, -1, 2, 5, -0.5, 1, 2, 3, 2])

/** Inversa de Gauss-Jordan em dupla precisão, independente da fórmula por cofatores. */
function gaussInverse(m: ArrayLike<number>, n: number): number[][] {
  const a = Array.from({ length: n }, (_, r) => [
    ...Array.from({ length: n }, (_, c) => m[c * n + r]!),
    ...Array.from({ length: n }, (_, c) => (r === c ? 1 : 0))
  ])
  for (let col = 0; col < n; col++) {
    let pivot = col
    for (let r = col + 1; r < n; r++) if (Math.abs(a[r]![col]!) > Math.abs(a[pivot]![col]!)) pivot = r
    ;[a[col], a[pivot]] = [a[pivot]!, a[col]!]
    const d = a[col]![col]!
    a[col] = a[col]!.map(v => v / d)
    for (let r = 0; r < n; r++) {
      if (r === col) continue
      const f = a[r]![col]!
      a[r] = a[r]!.map((v, c) => v - f * a[col]![c]!)
    }
  }
  return a.map(row => row.slice(n))
}

describe('M4 com matriz densa', () => {
  it('invert confere com a inversa de Gauss-Jordan', () => {
    const ref = gaussInverse(DENSE, 4)
    const inv = M4.invert(DENSE)
    for (let c = 0; c < 4; c++) for (let r = 0; r < 4; r++) expect(inv[c * 4 + r]).toBeCloseTo(ref[r]![c]!, 4)
  })

  it('invert × matriz dá a identidade', () => {
    expectVec(M4.mul(M4.invert(DENSE), DENSE), Array.from(M4.ident()), 4)
    expectVec(M4.mul(DENSE, M4.invert(DENSE)), Array.from(M4.ident()), 4)
  })

  it('mul confere com o produto por definição', () => {
    const other = new Float32Array([1, 2, -1, 3, 0.5, -2, 4, 1, 2, 1, 1, -3, 4, 0, 2, 1])
    const out = M4.mul(DENSE, other)
    for (let c = 0; c < 4; c++) {
      for (let r = 0; r < 4; r++) {
        let sum = 0
        for (let k = 0; k < 4; k++) sum += DENSE[k * 4 + r]! * other[c * 4 + k]!
        expect(out[c * 4 + r]).toBeCloseTo(sum, 4)
      }
    }
  })

  it('normal3 é a transposta da inversa do bloco 3×3', () => {
    const block = [0, 1, 2, 4, 5, 6, 8, 9, 10].map(i => DENSE[i]!)
    const inv = gaussInverse(block, 3)
    const n = M4.normal3(DENSE)
    // coluna c de n = linha c da inversa
    for (let c = 0; c < 3; c++) for (let r = 0; r < 3; r++) expect(n[c * 3 + r]).toBeCloseTo(inv[c]![r]!, 4)
  })

  it('det3 confere com o determinante por cofatores', () => {
    const [a, b, c, d, e, f, g, h, i] = [0, 1, 2, 4, 5, 6, 8, 9, 10].map(k => DENSE[k]!)
    expect(M4.det3(DENSE)).toBeCloseTo(a! * (e! * i! - f! * h!) - d! * (b! * i! - c! * h!) + g! * (b! * f! - c! * e!), 4)
  })

  it('point, dir e project usam os 16 elementos', () => {
    const p: Vec3 = [2, -3, 5]
    const w = DENSE[3]! * 2 + DENSE[7]! * -3 + DENSE[11]! * 5 + DENSE[15]!
    expect(M4.project(DENSE, p)[3]).toBeCloseTo(w, 5)
    expect(M4.project(DENSE, p)[0]).toBeCloseTo(DENSE[0]! * 2 + DENSE[4]! * -3 + DENSE[8]! * 5 + DENSE[12]!, 5)
    expect(M4.dir(DENSE, p)[2]).toBeCloseTo(DENSE[2]! * 2 + DENSE[6]! * -3 + DENSE[10]! * 5, 5)
  })
})
