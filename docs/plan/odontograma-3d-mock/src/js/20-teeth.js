/* ---------------------------------------------------------------------------
 * Geometria procedural dos dentes. Tudo em milímetros, no referencial local
 * do dente: +X distal, +Y oclusal/incisal, +Z vestibular; origem no colo
 * (junção cemento-esmalte). O espelhamento esquerdo/direito sai da matriz de
 * modelo, então "distal = +X" vale para os 32 dentes.
 * Medidas médias de coroa e raiz (Wheeler); o formato é uma aproximação
 * estilizada, suficiente para um mock. Em produção viria de um modelo GLB.
 * ------------------------------------------------------------------------- */

/** Malha indexada com normais suaves; fechada (necessário para o corte). */
class MeshBuilder {
  constructor() { this.p = []; this.i = [] }
  vertex(x, y, z) { this.p.push(x, y, z); return this.p.length / 3 - 1 }
  tri(a, b, c) { this.i.push(a, b, c) }
  quad(a, b, c, d) { this.i.push(a, b, c, a, c, d) }
  /** Empilha anéis (mesmo número de pontos) e fecha as pontas com leques. */
  rings(rings, bottom, top) {
    const n = rings[0].length
    const idx = rings.map(r => r.map(pt => this.vertex(pt[0], pt[1], pt[2])))
    for (let r = 0; r < idx.length - 1; r++) {
      for (let j = 0; j < n; j++) {
        const k = (j + 1) % n
        this.quad(idx[r][j], idx[r][k], idx[r + 1][k], idx[r + 1][j])
      }
    }
    const b = this.vertex(bottom[0], bottom[1], bottom[2])
    const t = this.vertex(top[0], top[1], top[2])
    const first = idx[0], last = idx[idx.length - 1]
    for (let j = 0; j < n; j++) {
      const k = (j + 1) % n
      this.tri(b, first[k], first[j])
      this.tri(t, last[j], last[k])
    }
    return this
  }
  append(mesh) {
    const base = this.p.length / 3
    for (let k = 0; k < mesh.positions.length; k++) this.p.push(mesh.positions[k])
    for (let k = 0; k < mesh.indices.length; k++) this.i.push(mesh.indices[k] + base)
    return this
  }
  build() { return finishMesh(new Float32Array(this.p), new Uint32Array(this.i)) }
}

/** Orienta os triângulos para fora (volume assinado positivo) e calcula normais por vértice. */
function finishMesh(positions, indices) {
  let vol = 0
  for (let k = 0; k < indices.length; k += 3) {
    const a = indices[k] * 3, b = indices[k + 1] * 3, c = indices[k + 2] * 3
    vol += positions[a] * (positions[b + 1] * positions[c + 2] - positions[b + 2] * positions[c + 1])
      - positions[a + 1] * (positions[b] * positions[c + 2] - positions[b + 2] * positions[c])
      + positions[a + 2] * (positions[b] * positions[c + 1] - positions[b + 1] * positions[c])
  }
  if (vol < 0) for (let k = 0; k < indices.length; k += 3) { const t = indices[k + 1]; indices[k + 1] = indices[k + 2]; indices[k + 2] = t }
  return { positions, indices, normals: computeNormals(positions, indices) }
}

function computeNormals(positions, indices) {
  const n = new Float32Array(positions.length)
  for (let k = 0; k < indices.length; k += 3) {
    const a = indices[k] * 3, b = indices[k + 1] * 3, c = indices[k + 2] * 3
    const ux = positions[b] - positions[a], uy = positions[b + 1] - positions[a + 1], uz = positions[b + 2] - positions[a + 2]
    const vx = positions[c] - positions[a], vy = positions[c + 1] - positions[a + 1], vz = positions[c + 2] - positions[a + 2]
    const nx = uy * vz - uz * vy, ny = uz * vx - ux * vz, nz = ux * vy - uy * vx
    n[a] += nx; n[a + 1] += ny; n[a + 2] += nz
    n[b] += nx; n[b + 1] += ny; n[b + 2] += nz
    n[c] += nx; n[c + 1] += ny; n[c + 2] += nz
  }
  for (let k = 0; k < n.length; k += 3) {
    const l = Math.hypot(n[k], n[k + 1], n[k + 2]) || 1
    n[k] /= l; n[k + 1] /= l; n[k + 2] /= l
  }
  return n
}

/** Cópia da malha com cada vértice passado por `fn(x, y, z, nx, ny, nz) → [x, y, z]`. */
function mapMesh(mesh, fn) {
  const p = new Float32Array(mesh.positions.length)
  for (let k = 0; k < p.length; k += 3) {
    const q = fn(mesh.positions[k], mesh.positions[k + 1], mesh.positions[k + 2], mesh.normals[k], mesh.normals[k + 1], mesh.normals[k + 2])
    p[k] = q[0]; p[k + 1] = q[1]; p[k + 2] = q[2]
  }
  return finishMesh(p, new Uint32Array(mesh.indices))
}

function mergeMeshes(list) {
  const b = new MeshBuilder()
  list.forEach(m => b.append(m))
  // As partes já estão orientadas; só recalcula normais sem refazer o teste de volume.
  const positions = new Float32Array(b.p), indices = new Uint32Array(b.i)
  return { positions, indices, normals: computeNormals(positions, indices) }
}

/* --- Especificação dos 16 dentes (superior e inferior, posições 1 a 8) ----- */

const cusp = (p, q, h) => ({ p, q, h })
const root = (o) => ({ x: 0, z: 0, sx: 0, sz: 0, bx: 0, bz: 0, k: 0.30, ...o })

const TOOTH_SPECS = {
  upper: [null,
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
  lower: [null,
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

const specOf = tooth => TOOTH_SPECS[isUpper(tooth) ? 'upper' : 'lower'][tooth % 10]

/* --- Coroa ----------------------------------------------------------------- */

const spow = (v, e) => Math.sign(v) * Math.pow(Math.abs(v), e)

/** Altura oclusal (fração da coroa) num ponto normalizado da mesa oclusal: cúspides, sulcos e fossa. */
function occlusalHeight(spec, p, q) {
  const molar = spec.cls === 'molar'
  const base = molar ? 0.74 : 0.68, amp = molar ? 0.26 : 0.32, sigma = molar ? 0.32 : 0.36
  let h = base
  for (const c of spec.cusps) {
    const dp = p - c.p * 1.2, dq = q - c.q * 1.22
    h += amp * c.h * Math.exp(-(dp * dp + dq * dq) / (2 * sigma * sigma))
  }
  h -= (molar ? 0.06 : 0.05) * Math.exp(-(p * p * (molar ? 1 : 0.25) + q * q) / (2 * 0.26 * 0.26))
  return h
}

/**
 * Pré-molares e molares: parede cervical → bojo → ombro arredondado → mesa
 * oclusal com cúspides. O bojo fica mais alto nas faces proximais (área de
 * contato) do que na vestibular e na lingual.
 */
function posteriorCrown(spec, d, inset = 0) {
  const { cMD, cBL } = spec
  // `inset` (mm) encolhe a coroa por dentro: é o núcleo de dentina sob o esmalte.
  const MD = spec.MD - 1.6 * inset, BL = spec.BL - 1.6 * inset, CH = spec.CH - inset
  const molar = spec.cls === 'molar'
  const e = 2 / (molar ? 3.1 : 2.35)
  const P = molar ? { ta: 0.60, kA: 0.90, tb: 0.40, kB: 0.64 } : { ta: 0.62, kA: 0.84, tb: 0.42, kB: 0.60 }
  const profile = (tau, tc, r0, r1, k) => {
    if (tau <= tc) return r0 + (r1 - r0) * Math.sin((Math.PI / 2) * (tau / tc))
    const s = ((tau - tc) / (1 - tc)) * 0.985
    return r1 * (k + (1 - k) * Math.sqrt(1 - s * s))
  }
  const unit = []
  for (let j = 0; j < d.seg; j++) {
    const u = (j / d.seg) * Math.PI * 2
    unit.push([spow(Math.cos(u), e), spow(Math.sin(u), e)])
  }
  const rim = unit.map(([p, q]) => CH * occlusalHeight(spec, p, q))
  const rows = d.wall + d.shoulder
  const rings = []
  let a = 0, b = 0
  for (let i = 0; i <= rows; i++) {
    const tau = 1 - Math.pow(1 - i / rows, 1.7)
    a = profile(tau, P.ta, cMD / 2, MD / 2, P.kA)
    b = profile(tau, P.tb, cBL / 2, BL / 2, P.kB)
    rings.push(unit.map(([p, q], j) => [a * p, tau * rim[j], b * q]))
  }
  for (let i = 1; i < d.cap; i++) {
    const s = 1 - i / d.cap
    rings.push(unit.map(([p, q]) => [a * p * s, CH * occlusalHeight(spec, p * s, q * s), b * q * s]))
  }
  return new MeshBuilder().rings(rings, [0, 0, 0], [0, CH * occlusalHeight(spec, 0, 0), 0]).build()
}

/** Parâmetros do shader para as faces: altura da coroa, fração incisal e meia-mesa oclusal. */
function crownParams(spec) {
  if (!spec.cusps) return { crown: [spec.CH, 0.84, 0], table: [0, 0] }
  const molar = spec.cls === 'molar'
  const rim = k => k + (1 - k) * 0.1726
  return { crown: [spec.CH, 0, 0], table: [spec.MD / 2 * rim(molar ? 0.90 : 0.84), spec.BL / 2 * rim(molar ? 0.64 : 0.60)] }
}

/** Incisivos e caninos: cunha com cíngulo na lingual, borda incisal fina (ou ponta de cúspide). */
function anteriorCrown(spec, d, inset = 0) {
  const { MD, BL, cMD, cBL, edge, lean } = spec
  const CH = spec.CH - 1.7 * inset
  const canine = spec.cls === 'canine'
  const e = 2 / 2.4
  const a0 = cMD / 2, a1 = MD / 2, b0 = cBL / 2
  const tc = canine ? 0.58 : 0.72
  const rows = d.wall + d.shoulder
  const rings = []
  for (let i = 0; i <= rows; i++) {
    const t = Math.pow(i / rows, 0.9)
    const cut = inset * smoothstep(0, 0.3, t)
    // Espessura vestíbulo-lingual: cresce até o cíngulo e afina até a borda.
    const s = clamp((t - 0.2) / 0.8, 0, 1)
    let th = t < 0.2 ? mix(cBL, BL, Math.sin((Math.PI / 2) * (t / 0.2))) : edge + (BL - edge) * Math.pow(1 - s, canine ? 1.25 : 1.55)
    th = Math.max(0.3, th - 2 * cut)
    const zLab = b0 + 0.45 * Math.sin(Math.PI * Math.pow(t, 0.8)) - lean * t * t - cut
    const b = th / 2, zc = zLab - b
    // Largura mésio-distal: abre até a área de contato e fecha (pouco no incisivo, muito no canino).
    let a = a0 + (a1 - a0) * Math.sin((Math.PI / 2) * Math.min(t / tc, 1))
    if (t > tc) {
      const k = (t - tc) / (1 - tc)
      a *= canine ? 1 - 0.80 * Math.pow(k, 1.5) : 1 - 0.05 * k * k
    }
    a = Math.max(0.3, a - cut)
    const ring = []
    for (let j = 0; j < d.seg; j++) {
      const u = (j / d.seg) * Math.PI * 2, cu = Math.cos(u)
      const p = spow(cu, e), q = spow(Math.sin(u), e)
      // Ângulos incisais arredondados: o distal (+X) mais que o mesial.
      const round = canine ? 0 : (cu > 0 ? 0.11 : 0.045) * MD * Math.pow(Math.abs(cu), 5) * smoothstep(0.55, 1, t)
      ring.push([a * p, CH * t - round, zc + b * q])
    }
    rings.push(ring)
  }
  const top = rings[rings.length - 1]
  const cz = top.reduce((sum, pt) => sum + pt[2], 0) / top.length
  return new MeshBuilder().rings(rings, [0, 0, 0], [0, CH + (canine ? 0.25 : 0.05), cz]).build()
}

function buildCrown(spec, d, inset = 0) {
  return spec.cusps ? posteriorCrown(spec, d, inset) : anteriorCrown(spec, d, inset)
}

/* --- Raízes ----------------------------------------------------------------- */

/** Eixo da raiz no parâmetro w (0 no topo, 1 no ápice). */
function rootAxis(r, w, yTop) {
  return [r.x + r.sx * w + r.bx * w * w, yTop - (yTop + r.len) * w, r.z + r.sz * w + r.bz * w * w]
}

/**
 * Tubo cônico fechado ao longo do eixo da raiz. `grow` soma ao raio (negativo:
 * dentina sob o cemento; positivo: ligamento periodontal). `canal` troca o
 * perfil pelo do canal radicular.
 */
function buildRootTube(r, d, o = {}) {
  const yTop = o.yTop ?? (r.start ? -r.start : 0.25)
  const w0 = o.w0 ?? 0, w1 = o.w1 ?? 1
  const grow = o.grow ?? 0
  const rings = []
  for (let i = 0; i < d.rootRings; i++) {
    const w = w0 + (w1 - w0) * (i / d.rootRings)
    const c = rootAxis(r, w, yTop)
    const capK = w < 0.88 ? 1 : Math.sqrt(Math.max(0, 1 - Math.pow((w - 0.88) / 0.12, 2)))
    let ra, rb
    if (o.canal) {
      ra = rb = (0.62 - 0.42 * w) * (o.canalScale ?? 1)
      if (r.rb > r.ra * 1.5) rb *= 1.7
    } else {
      // Nos multirradiculares a raiz nasce estreita, de dentro do tronco, e abre logo abaixo da furca.
      const neck = r.start ? 0.6 + 0.4 * smoothstep(0, 0.16, w) : 1
      const taper = (1 - (1 - r.k) * Math.pow(w, 1.25)) * Math.max(capK, 0.12) * neck
      ra = Math.max(r.ra * taper + grow, 0.08); rb = Math.max(r.rb * taper + grow, 0.08)
    }
    const ring = []
    for (let j = 0; j < d.rootSeg; j++) {
      const u = (j / d.rootSeg) * Math.PI * 2
      ring.push([c[0] + ra * Math.cos(u), c[1], c[2] + rb * Math.sin(u)])
    }
    rings.push(ring)
  }
  const top = rootAxis(r, w0, yTop), apex = rootAxis(r, w1, yTop)
  if (!o.canal) apex[1] -= Math.max(grow, 0)
  return new MeshBuilder().rings(rings, top, apex).build()
}

/** Tronco radicular dos multirradiculares: do colo até a furca. */
function buildTrunk(spec, d, grow = 0) {
  const len = spec.trunk
  const rings = []
  const a = spec.cMD / 2 * 0.985 + grow, b = spec.cBL / 2 * 0.985 + grow
  const e = 2 / 2.6
  const steps = Math.max(4, Math.round(d.rootRings * 0.6))
  for (let i = 0; i <= steps; i++) {
    const w = i / steps
    const k = (1 - 0.07 * w) * (w < 0.72 ? 1 : Math.sqrt(Math.max(0.05, 1 - Math.pow((w - 0.72) / 0.32, 2))))
    const ring = []
    for (let j = 0; j < d.rootSeg; j++) {
      const u = (j / d.rootSeg) * Math.PI * 2
      ring.push([a * k * spow(Math.cos(u), e), 0.25 - (len + 0.25) * w, b * k * spow(Math.sin(u), e)])
    }
    rings.push(ring)
  }
  return new MeshBuilder().rings(rings, [0, 0.25, 0], [0, -len - Math.max(grow, 0), 0]).build()
}

const DETAIL = {
  arch: { seg: 26, wall: 5, shoulder: 5, cap: 6, rootSeg: 14, rootRings: 9 },
  close: { seg: 56, wall: 9, shoulder: 9, cap: 12, rootSeg: 28, rootRings: 18 }
}

function buildRootsMesh(spec, d, o = {}) {
  const parts = spec.roots.map(r => buildRootTube(r, d, o))
  if (spec.trunk && !o.canal) parts.push(buildTrunk(spec, d, o.grow ?? 0))
  return mergeMeshes(parts)
}

/** Dente da arcada: coroa e raízes numa malha só (a cor muda no colo, pelo Y local). */
function buildToothMesh(spec, d = DETAIL.arch) {
  return mergeMeshes([buildCrown(spec, d), buildRootsMesh(spec, d)])
}

/** Implante: parafuso com roscas, pilar protético e a coroa por cima (malhas separadas). */
function buildImplantMesh(spec) {
  const L = Math.min(11.5, spec.roots[0].len - 2), R = Math.min(2.1, spec.cMD / 2 - 0.7)
  const rings = []
  const steps = 44, seg = 16
  for (let i = 0; i <= steps; i++) {
    const w = i / steps, y = -1.2 - L * w
    const thread = 0.26 * Math.max(0, Math.sin(w * Math.PI * 2 * 7)) * smoothstep(0, 0.08, w)
    const taper = w < 0.75 ? 1 : 1 - 0.45 * Math.pow((w - 0.75) / 0.25, 1.6)
    const rr = (R * 0.86 + thread) * taper
    const ring = []
    for (let j = 0; j < seg; j++) { const u = (j / seg) * Math.PI * 2; ring.push([rr * Math.cos(u), y, rr * Math.sin(u)]) }
    rings.push(ring)
  }
  const screw = new MeshBuilder().rings(rings, [0, -1.2, 0], [0, -1.2 - L - 0.3, 0]).build()
  const ab = []
  for (let i = 0; i <= 6; i++) {
    const w = i / 6, y = -1.3 + (spec.CH * 0.55 + 1.3) * w
    const rr = (R * 0.95) * (1 - 0.42 * w)
    const ring = []
    for (let j = 0; j < seg; j++) { const u = (j / seg) * Math.PI * 2; ring.push([rr * Math.cos(u), y, rr * Math.sin(u)]) }
    ab.push(ring)
  }
  const abutment = new MeshBuilder().rings(ab, [0, -1.3, 0], [0, spec.CH * 0.55, 0]).build()
  return mergeMeshes([screw, abutment])
}

/** Bráquete: bloquinho na face vestibular, a meia altura da coroa. */
function buildBracketMesh(spec) {
  const w = Math.min(3.4, spec.MD * 0.46), h = 2.9, t = 1.5
  const y = spec.CH * 0.52
  // A face vestibular fica em z = cBL/2 + bojo − inclinação; aproxima pelo meio da coroa.
  const z = spec.cusps ? spec.BL / 2 * 0.97 : spec.cBL / 2 + 0.40 - spec.lean * 0.27
  const b = new MeshBuilder()
  // Quatro vértices por face (sem compartilhar) para as arestas ficarem vivas.
  const face = (...pts) => { const v = pts.map(p => b.vertex(p[0], p[1], p[2])); b.quad(v[0], v[1], v[2], v[3]) }
  const box = (x0, x1, y0, y1, z0, z1) => {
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

/** Banda ortodôntica: anel em volta da coroa, um pouco acima do bojo. */
function buildBandMesh(spec) {
  const d = DETAIL.arch
  const crown = buildCrown(spec, { ...d, seg: 40 })
  // Reaproveita o contorno da coroa em duas alturas e empurra para fora.
  const y0 = spec.CH * 0.30, y1 = spec.CH * 0.62, off = 0.28
  const outline = (y) => {
    const pts = []
    const n = 40
    for (let j = 0; j < n; j++) {
      const u = (j / n) * Math.PI * 2
      pts.push(crownRadiusAt(spec, crown, y, u))
    }
    return pts
  }
  const lo = outline(y0), hi = outline(y1)
  const rings = [
    lo.map(p => [p[0] * (1 + off / Math.hypot(p[0], p[2])) * 0.985, y0 - 0.05, p[2] * (1 + off / Math.hypot(p[0], p[2])) * 0.985]),
    lo.map(p => [p[0] * (1 + off / Math.hypot(p[0], p[2])), y0, p[2] * (1 + off / Math.hypot(p[0], p[2]))]),
    hi.map(p => [p[0] * (1 + off / Math.hypot(p[0], p[2])), y1, p[2] * (1 + off / Math.hypot(p[0], p[2]))]),
    hi.map(p => [p[0] * (1 + off / Math.hypot(p[0], p[2])) * 0.985, y1 + 0.05, p[2] * (1 + off / Math.hypot(p[0], p[2])) * 0.985])
  ]
  return new MeshBuilder().rings(rings, [0, y0, 0], [0, y1, 0]).build()
}

/** Ponto do contorno externo da coroa na altura `y` e direção `u` (busca na malha). */
function crownRadiusAt(spec, crown, y, u) {
  const dx = Math.cos(u), dz = Math.sin(u)
  let best = 0
  const p = crown.positions
  for (let k = 0; k < p.length; k += 3) {
    if (Math.abs(p[k + 1] - y) > spec.CH * 0.12) continue
    const r = p[k] * dx + p[k + 2] * dz
    const side = Math.abs(-p[k] * dz + p[k + 2] * dx)
    if (side < 1.1 && r > best) best = r
  }
  return [best * dx, y, best * dz]
}

/* --- Arcada: posição e orientação de cada dente ---------------------------- */

/**
 * Linha das arcadas no plano oclusal (x para a esquerda do paciente, z para a
 * frente; origem na borda dos incisivos centrais superiores). Meia arcada;
 * a outra é o espelho. Passa pelo centro das coroas.
 */
const ARCH_CURVES = {
  upper: [[0, 0], [9, -2.2], [16, -7], [20.5, -14], [23, -22], [25.5, -32], [27.5, -42.5], [28.6, -53]],
  lower: [[0, -2.6], [7, -4.3], [13, -8], [17.5, -14.5], [20.5, -22], [23.5, -32], [25.5, -42.5], [26.8, -55]]
}

/** Polilinha densa (Catmull-Rom) com comprimento acumulado. */
function sampleCurve(points) {
  const last = points[points.length - 1], prev = points[points.length - 2]
  // Ponto fantasma antes (espelho na linha média) e depois (extrapolação) para a spline.
  const pts = [[-points[1][0], points[1][1]], ...points, [2 * last[0] - prev[0], 2 * last[1] - prev[1]]]
  const out = []
  for (let i = 1; i < pts.length - 2; i++) {
    const p0 = pts[i - 1], p1 = pts[i], p2 = pts[i + 1], p3 = pts[i + 2]
    for (let s = 0; s < 24; s++) {
      const t = s / 24, t2 = t * t, t3 = t2 * t
      const f = k => 0.5 * ((2 * p1[k]) + (-p0[k] + p2[k]) * t + (2 * p0[k] - 5 * p1[k] + 4 * p2[k] - p3[k]) * t2 + (-p0[k] + 3 * p1[k] - 3 * p2[k] + p3[k]) * t3)
      out.push([f(0), f(1)])
    }
  }
  out.push(points[points.length - 1])
  const len = [0]
  for (let i = 1; i < out.length; i++) len.push(len[i - 1] + Math.hypot(out[i][0] - out[i - 1][0], out[i][1] - out[i - 1][1]))
  return { pts: out, len }
}

function curveAt(curve, s) {
  const { pts, len } = curve
  s = clamp(s, 0, len[len.length - 1] - 1e-4)
  let i = 1
  while (i < len.length - 1 && len[i] < s) i++
  const t = (s - len[i - 1]) / (len[i] - len[i - 1] || 1)
  const a = pts[i - 1], b = pts[i]
  const tan = V3.norm([b[0] - a[0], 0, b[1] - a[1]])
  return { x: mix(a[0], b[0], t), z: mix(a[1], b[1], t), tx: tan[0], tz: tan[2] }
}

/**
 * Altura da ponta de cada coroa em relação ao plano oclusal. Os anteriores
 * superiores descem e os inferiores sobem: é a sobremordida.
 */
const TIP_LEVEL = {
  upper: [0, -1.3, -0.7, -0.9, 0.1, 0.25, 0.25, 0.25, 0.5],
  lower: [0, 1.1, 1.0, 0.7, -0.1, -0.25, -0.25, -0.25, -0.4]
}

/** Inclinação do plano oclusal em relação ao crânio (plano de Frankfurt). */
const OCCLUSAL_TILT = 8 * DEG
/** Arcada → crânio: gira em X na borda incisal; os dentes de trás sobem. */
const ARCH_TO_SKULL = M4.rotX(OCCLUSAL_TILT)
/** Eixo da articulação temporomandibular, no referencial da arcada. */
const HINGE = { y: 34, z: -88, x: 50 }

/** Abertura da mandíbula (radianos): gira em torno do eixo dos côndilos. */
function jawMatrix(angle) {
  return M4.mulAll(M4.translate(0, HINGE.y, HINGE.z), M4.rotX(angle), M4.translate(0, -HINGE.y, -HINGE.z))
}

/**
 * Posição de cada dente permanente no referencial da arcada. `local` leva do
 * referencial do dente ao da arcada; nos quadrantes 2 e 4 ela espelha.
 */
function layoutTeeth() {
  const out = []
  for (const arch of ['upper', 'lower']) {
    const curve = sampleCurve(ARCH_CURVES[arch])
    const upper = arch === 'upper'
    let walked = 0
    for (let pos = 1; pos <= 8; pos++) {
      const spec = TOOTH_SPECS[arch][pos]
      const c = curveAt(curve, walked + spec.MD / 2)
      walked += spec.MD
      for (const left of [true, false]) {
        const quadrant = upper ? (left ? 2 : 1) : (left ? 3 : 4)
        const tooth = quadrant * 10 + pos
        const sx = left ? 1 : -1
        const distal = [c.tx * sx, 0, c.tz]
        // Vestibular: normal da curva apontando para fora da arcada.
        const buccal = [-c.tz * sx, 0, c.tx]
        const occl = [0, upper ? -1 : 1, 0]
        const tipPoint = [c.x * sx, TIP_LEVEL[arch][pos], c.z]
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
