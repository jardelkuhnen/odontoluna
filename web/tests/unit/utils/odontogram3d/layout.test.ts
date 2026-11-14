import { describe, expect, it } from 'vitest'
import {
  ARCH_CURVES, ARCH_TO_SKULL, HINGE, OCCLUSAL_TILT, TIP_LEVEL, curveAt, jawMatrix, layoutTeeth, quadrantOf, sampleCurve
} from '~/utils/odontogram3d/layout'
import { DEG, M4 } from '~/utils/odontogram3d/math'
import { toothSpec } from '~/utils/odontogram3d/teeth'

const teeth = layoutTeeth()
const byTooth = (n: number) => teeth.find(t => t.tooth === n)!
/** Ponto da arcada onde fica a ponta (origem do dente + CH acima, no eixo local). */
const tip = (n: number): number[] => {
  const t = byTooth(n)
  return Array.from(M4.point(t.local, [0, t.spec.CH, 0]))
}

describe('sampleCurve', () => {
  const curve = sampleCurve(ARCH_CURVES.upper)

  it('passa pelo primeiro e pelo último ponto de controle', () => {
    expect(curve.pts[0]).toEqual([0, 0])
    expect(curve.pts[curve.pts.length - 1]).toEqual([28.6, -53])
  })

  it('tem 24 amostras por segmento mais o ponto final', () => {
    expect(curve.pts).toHaveLength((ARCH_CURVES.upper.length - 1) * 24 + 1)
    expect(curve.len).toHaveLength(curve.pts.length)
  })

  it('o comprimento acumulado começa em zero e cresce', () => {
    expect(curve.len[0]).toBe(0)
    for (let i = 1; i < curve.len.length; i++) expect(curve.len[i]!).toBeGreaterThan(curve.len[i - 1]!)
  })

  it('o comprimento total é maior que a corda e menor que a soma dos segmentos retos × 1,05', () => {
    const total = curve.len[curve.len.length - 1]!
    expect(total).toBeGreaterThan(Math.hypot(28.6, 53))
    let poly = 0
    const c = ARCH_CURVES.upper
    for (let i = 1; i < c.length; i++) poly += Math.hypot(c[i]![0] - c[i - 1]![0], c[i]![1] - c[i - 1]![1])
    expect(total).toBeLessThan(poly * 1.05)
  })

  it('a curva começa tangente à linha média (espelho): dx/ds ≈ 1, dz/ds ≈ 0', () => {
    const a = curveAt(curve, 0)
    expect(a.tx).toBeGreaterThan(0.95)
    expect(Math.abs(a.tz)).toBeLessThan(0.3)
  })
})

describe('curveAt', () => {
  it('segmento de comprimento zero não gera NaN (divisão protegida)', () => {
    const curve = { pts: [[0, 0], [0, 0], [3, 0]] as Array<[number, number]>, len: [0, 0, 3] }
    const c = curveAt(curve, 0)
    expect([c.x, c.z, c.tx, c.tz].every(Number.isFinite)).toBe(true)
    expect(c.x).toBe(0)
    const d = curveAt({ pts: [[2, 5], [2, 5]], len: [0, 0] }, 1)
    expect(d).toEqual({ x: 2, z: 5, tx: 0, tz: 0 })
  })

  const curve = sampleCurve(ARCH_CURVES.lower)

  it('em s=0 devolve o início', () => {
    const c = curveAt(curve, 0)
    expect(c.x).toBeCloseTo(0, 6)
    expect(c.z).toBeCloseTo(-2.6, 6)
  })

  it('limita s ao comprimento total', () => {
    const end = curveAt(curve, 1e6)
    expect(end.x).toBeCloseTo(26.8, 2)
    expect(end.z).toBeCloseTo(-55, 2)
    expect(curveAt(curve, -5).x).toBeCloseTo(0, 6)
  })

  it('a tangente é unitária e aponta para a distal (z diminui)', () => {
    for (let s = 0; s < 60; s += 7) {
      const c = curveAt(curve, s)
      expect(Math.hypot(c.tx, c.tz)).toBeCloseTo(1, 5)
    }
    expect(curveAt(curve, 50).tz).toBeLessThan(-0.5)
  })

  it('interpola dentro do segmento', () => {
    const total = curve.len[curve.len.length - 1]!
    const a = curveAt(curve, total * 0.4)
    const b = curveAt(curve, total * 0.4 + 0.5)
    expect(Math.hypot(b.x - a.x, b.z - a.z)).toBeCloseTo(0.5, 1)
  })
})

describe('quadrantOf', () => {
  it('numera como o FDI', () => {
    expect(quadrantOf('upper', false)).toBe(1)
    expect(quadrantOf('upper', true)).toBe(2)
    expect(quadrantOf('lower', true)).toBe(3)
    expect(quadrantOf('lower', false)).toBe(4)
  })
})

describe('layoutTeeth', () => {
  it('posiciona os 32 dentes permanentes, sem repetir número', () => {
    expect(teeth).toHaveLength(32)
    const nums = teeth.map(t => t.tooth).sort((a, b) => a - b)
    expect(new Set(nums).size).toBe(32)
    const expected = [11, 12, 13, 14, 15, 16, 17, 18, 21, 22, 23, 24, 25, 26, 27, 28, 31, 32, 33, 34, 35, 36, 37, 38, 41, 42, 43, 44, 45, 46, 47, 48]
    expect(nums).toEqual(expected)
  })

  it('arcada, posição, lado e especificação de cada dente', () => {
    for (const t of teeth) {
      const q = Math.floor(t.tooth / 10)
      expect(t.pos).toBe(t.tooth % 10)
      expect(t.upper).toBe(q <= 2)
      expect(t.arch).toBe(q <= 2 ? 'upper' : 'lower')
      expect(t.left).toBe(q === 2 || q === 3)
      expect(t.spec).toBe(toothSpec(t.arch, t.pos))
    }
  })

  it('espelha (determinante negativo) só nos quadrantes 2 e 4', () => {
    for (const t of teeth) {
      const q = Math.floor(t.tooth / 10)
      expect(t.mirrored).toBe(q === 2 || q === 4)
    }
  })

  it('o dente da esquerda é o espelho do da direita em X', () => {
    for (const [a, b] of [[11, 21], [16, 26], [38, 48], [33, 43]] as const) {
      const pa = tip(a)
      const pb = tip(b)
      expect(pa[0]!).toBeCloseTo(-pb[0]!, 4)
      expect(pa[1]!).toBeCloseTo(pb[1]!, 4)
      expect(pa[2]!).toBeCloseTo(pb[2]!, 4)
    }
  })

  it('a ponta do incisivo central superior fica na linha média, na frente', () => {
    const p11 = tip(11)
    expect(Math.abs(p11[0]!)).toBeLessThan(MD_HALF(11) + 0.5)
    expect(p11[2]!).toBeGreaterThan(-3)
  })

  it('vizinhos ficam à distância de metade da soma das larguras (com tolerância)', () => {
    for (const q of [1, 2, 3, 4]) {
      for (let pos = 1; pos < 8; pos++) {
        const a = byTooth(q * 10 + pos)
        const b = byTooth(q * 10 + pos + 1)
        const [ax, , az] = M4.point(a.local, [0, a.spec.CH, 0])
        const [bx, , bz] = M4.point(b.local, [0, b.spec.CH, 0])
        const dist = Math.hypot(ax! - bx!, az! - bz!)
        const expected = (a.spec.MD + b.spec.MD) / 2
        expect(Math.abs(dist - expected)).toBeLessThan(expected * 0.18)
      }
    }
  })

  it('a arcada se afasta da linha média para trás, e z diminui', () => {
    for (let pos = 1; pos < 8; pos++) {
      const a = tip(10 + pos)
      const b = tip(10 + pos + 1)
      expect(Math.abs(b[0]!)).toBeGreaterThan(Math.abs(a[0]!) - 1)
      expect(b[2]!).toBeLessThan(a[2]!)
    }
  })

  it('sobremordida: os anteriores superiores descem, os inferiores sobem', () => {
    const upperTip = tip(11)[1]!
    const lowerTip = tip(31)[1]!
    expect(upperTip).toBeCloseTo(TIP_LEVEL.upper[0]!, 6)
    expect(lowerTip).toBeCloseTo(TIP_LEVEL.lower[0]!, 6)
    expect(lowerTip).toBeGreaterThan(upperTip)
  })

  it('a coroa vai para dentro da boca: o eixo oclusal do superior aponta para baixo e o do inferior para cima', () => {
    const up = M4.dir(byTooth(16).local, [0, 1, 0])
    const down = M4.dir(byTooth(46).local, [0, 1, 0])
    expect(up[1]!).toBeLessThan(0)
    expect(down[1]!).toBeGreaterThan(0)
  })

  it('o vestibular local (+Z) aponta para fora da arcada', () => {
    for (const n of [11, 16, 21, 26, 36, 46]) {
      const t = byTooth(n)
      const origin = tip(n)
      const buccal = M4.dir(t.local, [0, 0, 1])
      // Afastar-se da linha média/centro: o produto com a posição horizontal relativa ao centro da arcada é positivo.
      const cx = 0
      const cz = -30
      const outward = (origin[0]! - cx) * buccal[0]! + (origin[2]! - cz) * buccal[2]!
      expect(outward).toBeGreaterThan(0)
    }
  })

  it('o distal local (+X) de um dente do lado direito vai em direção a -X do paciente', () => {
    const d = M4.dir(byTooth(16).local, [1, 0, 0])
    expect(d[0]!).toBeLessThan(0)
    const e = M4.dir(byTooth(26).local, [1, 0, 0])
    expect(e[0]!).toBeGreaterThan(0)
  })
})

function MD_HALF(n: number): number {
  return byTooth(n).spec.MD / 2
}

describe('jawMatrix', () => {
  it('com ângulo 0 é a identidade', () => {
    const m = jawMatrix(0)
    const id = M4.ident()
    for (let i = 0; i < 16; i++) expect(m[i]!).toBeCloseTo(id[i]!, 6)
  })

  it('mantém o eixo da articulação parado', () => {
    const p = M4.point(jawMatrix(0.4), [0, HINGE.y, HINGE.z])
    expect(p[0]!).toBeCloseTo(0, 5)
    expect(p[1]!).toBeCloseTo(HINGE.y, 5)
    expect(p[2]!).toBeCloseTo(HINGE.z, 5)
  })

  it('abrir a boca baixa a borda incisal do inferior e afasta da arcada superior', () => {
    const t = byTooth(31)
    const tipPoint = M4.point(t.local, [0, t.spec.CH, 0])
    const closed = M4.point(jawMatrix(0), tipPoint)
    const open = M4.point(jawMatrix(15 * DEG), tipPoint)
    expect(open[1]!).toBeLessThan(closed[1]! - 5)
  })

  it('é uma rotação em X: preserva comprimento e a coordenada X', () => {
    const p = [12, 7, -20] as const
    const q = M4.point(jawMatrix(0.3), p)
    expect(q[0]!).toBeCloseTo(12, 5)
    const rel = Math.hypot(7 - HINGE.y, -20 - HINGE.z)
    expect(Math.hypot(q[1]! - HINGE.y, q[2]! - HINGE.z)).toBeCloseTo(rel, 4)
  })
})

describe('constantes do crânio', () => {
  it('a inclinação do plano oclusal é 8°', () => {
    expect(OCCLUSAL_TILT).toBeCloseTo(8 * DEG, 10)
    const expected = M4.rotX(OCCLUSAL_TILT)
    for (let i = 0; i < 16; i++) expect(ARCH_TO_SKULL[i]!).toBeCloseTo(expected[i]!, 6)
  })

  it('TIP_LEVEL tem uma altura por posição, nas duas arcadas', () => {
    expect(TIP_LEVEL.upper).toHaveLength(8)
    expect(TIP_LEVEL.lower).toHaveLength(8)
  })
})
