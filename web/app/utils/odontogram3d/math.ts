/**
 * Álgebra mínima da vista 3D do odontograma: vetores como tuplas [x, y, z] e
 * matrizes 4×4 em `Float32Array` por colunas (convenção do WebGL). Funções
 * puras, sem DOM nem WebGL. Importar pelo caminho
 * (`~/utils/odontogram3d/math`): a pasta não tem `index.ts` de propósito.
 */

export type Vec3 = readonly [number, number, number]

/** Matriz 4×4 por colunas: o elemento da linha `r` e coluna `c` é `m[c * 4 + r]`. */
export type Mat4 = Float32Array

/** Matriz 3×3 por colunas, usada para normais. */
export type Mat3 = Float32Array

export const DEG = Math.PI / 180

export const clamp = (v: number, a: number, b: number): number => Math.min(b, Math.max(a, v))

export const mix = (a: number, b: number, t: number): number => a + (b - a) * t

export const smoothstep = (a: number, b: number, x: number): number => {
  const t = clamp((x - a) / (b - a), 0, 1)
  return t * t * (3 - 2 * t)
}

export const V3 = {
  add: (a: Vec3, b: Vec3): Vec3 => [a[0] + b[0], a[1] + b[1], a[2] + b[2]],
  sub: (a: Vec3, b: Vec3): Vec3 => [a[0] - b[0], a[1] - b[1], a[2] - b[2]],
  scale: (a: Vec3, s: number): Vec3 => [a[0] * s, a[1] * s, a[2] * s],
  dot: (a: Vec3, b: Vec3): number => a[0] * b[0] + a[1] * b[1] + a[2] * b[2],
  cross: (a: Vec3, b: Vec3): Vec3 => [
    a[1] * b[2] - a[2] * b[1],
    a[2] * b[0] - a[0] * b[2],
    a[0] * b[1] - a[1] * b[0]
  ],
  len: (a: Vec3): number => Math.hypot(a[0], a[1], a[2]),
  /** Vetor unitário; o vetor nulo volta como está (sem NaN). */
  norm: (a: Vec3): Vec3 => {
    const l = Math.hypot(a[0], a[1], a[2]) || 1
    return [a[0] / l, a[1] / l, a[2] / l]
  },
  lerp: (a: Vec3, b: Vec3, t: number): Vec3 => [
    a[0] + (b[0] - a[0]) * t,
    a[1] + (b[1] - a[1]) * t,
    a[2] + (b[2] - a[2]) * t
  ]
}

export const M4 = {
  ident(): Mat4 {
    const m = new Float32Array(16)
    m[0] = m[5] = m[10] = m[15] = 1
    return m
  },

  /** `a × b`: aplica `b` primeiro e depois `a`. */
  mul(a: Mat4, b: Mat4): Mat4 {
    const o = new Float32Array(16)
    for (let c = 0; c < 4; c++) {
      for (let r = 0; r < 4; r++) {
        o[c * 4 + r] = a[r]! * b[c * 4]! + a[4 + r]! * b[c * 4 + 1]! + a[8 + r]! * b[c * 4 + 2]! + a[12 + r]! * b[c * 4 + 3]!
      }
    }
    return o
  },

  /** Produto da esquerda para a direita: `mulAll(a, b, c) = a × b × c`. */
  mulAll(first: Mat4, ...rest: Mat4[]): Mat4 {
    return rest.reduce((acc, m) => M4.mul(acc, m), first)
  },

  translate(x: number, y: number, z: number): Mat4 {
    const m = M4.ident()
    m[12] = x
    m[13] = y
    m[14] = z
    return m
  },

  scale(x: number, y: number, z: number): Mat4 {
    const m = M4.ident()
    m[0] = x
    m[5] = y
    m[10] = z
    return m
  },

  rotX(a: number): Mat4 {
    const m = M4.ident()
    const c = Math.cos(a)
    const s = Math.sin(a)
    m[5] = c
    m[6] = s
    m[9] = -s
    m[10] = c
    return m
  },

  rotY(a: number): Mat4 {
    const m = M4.ident()
    const c = Math.cos(a)
    const s = Math.sin(a)
    m[0] = c
    m[2] = -s
    m[8] = s
    m[10] = c
    return m
  },

  rotZ(a: number): Mat4 {
    const m = M4.ident()
    const c = Math.cos(a)
    const s = Math.sin(a)
    m[0] = c
    m[1] = s
    m[4] = -s
    m[5] = c
    return m
  },

  /** Matriz cujas colunas são os eixos x, y, z e a origem. */
  basis(x: Vec3, y: Vec3, z: Vec3, o: Vec3): Mat4 {
    const m = M4.ident()
    m[0] = x[0]
    m[1] = x[1]
    m[2] = x[2]
    m[4] = y[0]
    m[5] = y[1]
    m[6] = y[2]
    m[8] = z[0]
    m[9] = z[1]
    m[10] = z[2]
    m[12] = o[0]
    m[13] = o[1]
    m[14] = o[2]
    return m
  },

  perspective(fovy: number, aspect: number, near: number, far: number): Mat4 {
    const f = 1 / Math.tan(fovy / 2)
    const m = new Float32Array(16)
    m[0] = f / aspect
    m[5] = f
    m[10] = (far + near) / (near - far)
    m[11] = -1
    m[14] = (2 * far * near) / (near - far)
    return m
  },

  lookAt(eye: Vec3, target: Vec3, up: Vec3): Mat4 {
    const z = V3.norm(V3.sub(eye, target))
    const x = V3.norm(V3.cross(up, z))
    const y = V3.cross(z, x)
    const m = M4.ident()
    m[0] = x[0]
    m[4] = x[1]
    m[8] = x[2]
    m[12] = -V3.dot(x, eye)
    m[1] = y[0]
    m[5] = y[1]
    m[9] = y[2]
    m[13] = -V3.dot(y, eye)
    m[2] = z[0]
    m[6] = z[1]
    m[10] = z[2]
    m[14] = -V3.dot(z, eye)
    return m
  },

  /** Inversa geral 4×4. Matriz singular não dá erro: o resultado não tem sentido. */
  invert(m: Mat4): Mat4 {
    const o = new Float32Array(16)
    const a00 = m[0]!, a01 = m[1]!, a02 = m[2]!, a03 = m[3]!
    const a10 = m[4]!, a11 = m[5]!, a12 = m[6]!, a13 = m[7]!
    const a20 = m[8]!, a21 = m[9]!, a22 = m[10]!, a23 = m[11]!
    const a30 = m[12]!, a31 = m[13]!, a32 = m[14]!, a33 = m[15]!
    const b00 = a00 * a11 - a01 * a10, b01 = a00 * a12 - a02 * a10, b02 = a00 * a13 - a03 * a10
    const b03 = a01 * a12 - a02 * a11, b04 = a01 * a13 - a03 * a11, b05 = a02 * a13 - a03 * a12
    const b06 = a20 * a31 - a21 * a30, b07 = a20 * a32 - a22 * a30, b08 = a20 * a33 - a23 * a30
    const b09 = a21 * a32 - a22 * a31, b10 = a21 * a33 - a23 * a31, b11 = a22 * a33 - a23 * a32
    const det = 1 / ((b00 * b11 - b01 * b10 + b02 * b09 + b03 * b08 - b04 * b07 + b05 * b06) || 1e-20)
    o[0] = (a11 * b11 - a12 * b10 + a13 * b09) * det
    o[1] = (a02 * b10 - a01 * b11 - a03 * b09) * det
    o[2] = (a31 * b05 - a32 * b04 + a33 * b03) * det
    o[3] = (a22 * b04 - a21 * b05 - a23 * b03) * det
    o[4] = (a12 * b08 - a10 * b11 - a13 * b07) * det
    o[5] = (a00 * b11 - a02 * b08 + a03 * b07) * det
    o[6] = (a32 * b02 - a30 * b05 - a33 * b01) * det
    o[7] = (a20 * b05 - a22 * b02 + a23 * b01) * det
    o[8] = (a10 * b10 - a11 * b08 + a13 * b06) * det
    o[9] = (a01 * b08 - a00 * b10 - a03 * b06) * det
    o[10] = (a30 * b04 - a31 * b02 + a33 * b00) * det
    o[11] = (a21 * b02 - a20 * b04 - a23 * b00) * det
    o[12] = (a11 * b07 - a10 * b09 - a12 * b06) * det
    o[13] = (a00 * b09 - a01 * b07 + a02 * b06) * det
    o[14] = (a31 * b01 - a30 * b03 - a32 * b00) * det
    o[15] = (a20 * b03 - a21 * b01 + a22 * b00) * det
    return o
  },

  /** Aplica a matriz a um ponto (com translação). */
  point(m: Mat4, p: Vec3): Vec3 {
    return [
      m[0]! * p[0] + m[4]! * p[1] + m[8]! * p[2] + m[12]!,
      m[1]! * p[0] + m[5]! * p[1] + m[9]! * p[2] + m[13]!,
      m[2]! * p[0] + m[6]! * p[1] + m[10]! * p[2] + m[14]!
    ]
  },

  /** Aplica a matriz a uma direção (sem translação). */
  dir(m: Mat4, d: Vec3): Vec3 {
    return [
      m[0]! * d[0] + m[4]! * d[1] + m[8]! * d[2],
      m[1]! * d[0] + m[5]! * d[1] + m[9]! * d[2],
      m[2]! * d[0] + m[6]! * d[1] + m[10]! * d[2]
    ]
  },

  /** Projeta um ponto por uma matriz 4×4 completa; devolve [x, y, z, w] em clip space. */
  project(m: Mat4, p: Vec3): [number, number, number, number] {
    return [
      m[0]! * p[0] + m[4]! * p[1] + m[8]! * p[2] + m[12]!,
      m[1]! * p[0] + m[5]! * p[1] + m[9]! * p[2] + m[13]!,
      m[2]! * p[0] + m[6]! * p[1] + m[10]! * p[2] + m[14]!,
      m[3]! * p[0] + m[7]! * p[1] + m[11]! * p[2] + m[15]!
    ]
  },

  /**
   * Transposta da inversa do bloco 3×3 (para normais). Com matriz espelhada
   * (determinante negativo) o resultado continua apontando para fora.
   */
  normal3(m: Mat4): Mat3 {
    const a = m[0]!, b = m[1]!, c = m[2]!
    const d = m[4]!, e = m[5]!, f = m[6]!
    const g = m[8]!, h = m[9]!, i = m[10]!
    const A = e * i - f * h, B = f * g - d * i, C = d * h - e * g
    const det = 1 / ((a * A + b * B + c * C) || 1e-20)
    return new Float32Array([
      A * det, B * det, C * det,
      (c * h - b * i) * det, (a * i - c * g) * det, (b * g - a * h) * det,
      (b * f - c * e) * det, (c * d - a * f) * det, (a * e - b * d) * det
    ])
  },

  /** Determinante do bloco 3×3; negativo quando a matriz espelha. */
  det3(m: Mat4): number {
    return m[0]! * (m[5]! * m[10]! - m[6]! * m[9]!)
      - m[4]! * (m[1]! * m[10]! - m[2]! * m[9]!)
      + m[8]! * (m[1]! * m[6]! - m[2]! * m[5]!)
  }
}
