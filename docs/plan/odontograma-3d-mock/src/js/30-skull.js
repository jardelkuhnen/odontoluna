/* ---------------------------------------------------------------------------
 * Crânio e mandíbula procedurais. Cada osso é um campo de distância (SDF)
 * montado com primitivas simples (elipsoides, cápsulas) unidas com suavização,
 * e vira malha por "surface nets". Os alvéolos saem da posição real de cada
 * raiz, então osso e dentes sempre se encaixam.
 * Referenciais: o crânio fica no plano de Frankfurt (S); maxila alveolar e
 * mandíbula são descritas no referencial da arcada (A), inclinado 8°.
 * Anatomia aproximada, para mock. Em produção: malha GLB de um modelo real.
 * ------------------------------------------------------------------------- */

const smin = (a, b, k) => { const h = Math.max(k - Math.abs(a - b), 0) / k; return Math.min(a, b) - h * h * k * 0.25 }
const smax = (a, b, k) => -smin(-a, -b, k)

function sdEllipsoid(x, y, z, cx, cy, cz, rx, ry, rz) {
  const px = x - cx, py = y - cy, pz = z - cz
  const k0 = Math.hypot(px / rx, py / ry, pz / rz)
  if (k0 < 1e-6) return -Math.min(rx, ry, rz)
  const k1 = Math.hypot(px / (rx * rx), py / (ry * ry), pz / (rz * rz))
  return k0 * (k0 - 1) / k1
}

function sdCapsule(x, y, z, ax, ay, az, bx, by, bz, r) {
  const pax = x - ax, pay = y - ay, paz = z - az
  const bax = bx - ax, bay = by - ay, baz = bz - az
  const h = clamp((pax * bax + pay * bay + paz * baz) / (bax * bax + bay * bay + baz * baz), 0, 1)
  return Math.hypot(pax - bax * h, pay - bay * h, paz - baz * h) - r
}

/** Cápsula de seção elíptica: raio `rh` na horizontal e `rv` na vertical (corpo da mandíbula). */
function sdOvalSegment(x, y, z, ax, ay, az, bx, by, bz, rh, rv) {
  const pax = x - ax, pay = y - ay, paz = z - az
  const bax = bx - ax, bay = by - ay, baz = bz - az
  const h = clamp((pax * bax + pay * bay + paz * baz) / (bax * bax + bay * bay + baz * baz), 0, 1)
  const vx = pax - bax * h, vy = pay - bay * h, vz = paz - baz * h
  const k = Math.hypot(Math.hypot(vx, vz) / rh, vy / rv)
  return (k - 1) * Math.min(rh, rv)
}

/** Distância assinada a um polígono 2D (pontos [u, v]); negativa dentro. */
function sdPolygon(u, v, pts) {
  let d = Infinity, inside = false
  for (let i = 0, j = pts.length - 1; i < pts.length; j = i++) {
    const ex = pts[j][0] - pts[i][0], ey = pts[j][1] - pts[i][1]
    const wx = u - pts[i][0], wy = v - pts[i][1]
    const t = clamp((wx * ex + wy * ey) / (ex * ex + ey * ey), 0, 1)
    const bx = wx - ex * t, by = wy - ey * t
    d = Math.min(d, bx * bx + by * by)
    if ((pts[i][1] > v) !== (pts[j][1] > v) && u < pts[i][0] + (ex * (v - pts[i][1])) / ey) inside = !inside
  }
  return (inside ? -1 : 1) * Math.sqrt(d)
}

/* --- Alvéolos --------------------------------------------------------------- */

/**
 * Para cada dente do lado esquerdo: matriz arcada → dente e as cápsulas que
 * envolvem tronco e raízes. O osso é a união delas, cortada na crista
 * alveolar (1,6 mm abaixo do colo).
 */
function socketsFor(layout, arch) {
  return layout.filter(t => t.arch === arch && t.left).map((t) => {
    const s = t.spec
    const caps = []
    if (s.trunk) caps.push([0, 0, 0, 0, -s.trunk, 0, Math.max(s.cMD, s.cBL) / 2 + 1.6])
    for (const r of s.roots) {
      const yTop = r.start ? -r.start : 0.25
      const a = rootAxis(r, 0, yTop), m = rootAxis(r, 0.55, yTop), b = rootAxis(r, 1, yTop)
      const rad = Math.max(r.ra, r.rb)
      caps.push([a[0], a[1], a[2], m[0], m[1], m[2], rad + 1.9])
      caps.push([m[0], m[1], m[2], b[0], b[1] - 0.8, b[2], rad * 0.62 + 1.9])
    }
    const reach = Math.max(...s.roots.map(r => r.len)) + 8
    return { inv: M4.invert(t.local), caps, reach, cy: -reach / 2 + 2 }
  })
}

function sdSockets(sockets, x, y, z) {
  let d = 1e9
  for (const s of sockets) {
    const m = s.inv
    const lx = m[0] * x + m[4] * y + m[8] * z + m[12]
    const ly = m[1] * x + m[5] * y + m[9] * z + m[13]
    const lz = m[2] * x + m[6] * y + m[10] * z + m[14]
    // Longe do dente: a distância ao centro já basta como cota.
    const far = Math.hypot(lx, ly - s.cy, lz) - s.reach
    if (far > 6) continue
    let t = 1e9
    for (const c of s.caps) t = Math.min(t, sdCapsule(lx, ly, lz, c[0], c[1], c[2], c[3], c[4], c[5], c[6]))
    t = smax(t, ly + 1.6, 1.2)
    d = smin(d, t, 3.2)
  }
  return d
}

const COS_T = Math.cos(OCCLUSAL_TILT), SIN_T = Math.sin(OCCLUSAL_TILT)

/* --- Crânio (neurocrânio, face e processo alveolar superior) ---------------- */

function makeSkullSdf(layout) {
  const sockets = socketsFor(layout, 'upper')
  return function sdSkull(x, y, z) {
    x = Math.abs(x)
    // Calota e base do crânio.
    let d = sdEllipsoid(x, y, z, 0, 100, -98, 72, 68, 92)
    d = smin(d, sdEllipsoid(x, y, z, 0, 76, -148, 54, 44, 40), 14)
    d = smin(d, sdEllipsoid(x, y, z, 0, 106, -46, 57, 50, 44), 16)            // frontal: testa larga
    if (y < 80 && z > -135) d = smin(d, sdCapsule(x, y, z, 58, 56, -104, 54, 37, -100, 8), 7)
    if (z > -118 && y < 112) {
      // Face.
      let f = sdCapsule(x, y, z, 0, 87, -5, 30, 90, -8, 5.2)                  // glabela e arco superciliar
      f = smin(f, sdCapsule(x, y, z, 30, 90, -8, 52, 85, -22, 5), 4)
      f = smin(f, sdCapsule(x, y, z, 0, 81, -7, 0, 63, 0.5, 5), 5)            // ossos nasais
      f = smin(f, sdCapsule(x, y, z, 11.5, 77, -10, 15.5, 38, -6, 5.6), 5)    // processo frontal da maxila
      f = smin(f, sdEllipsoid(x, y, z, 25, 41, -19, 17, 17, 15), 6)           // corpo da maxila
      f = smin(f, sdCapsule(x, y, z, 16, 54.5, -9, 46, 53, -19, 4.4), 4)      // rebordo infraorbitário
      f = smin(f, sdEllipsoid(x, y, z, 46, 49, -23, 11.5, 11, 10), 5)         // osso zigomático
      f = smin(f, sdCapsule(x, y, z, 51, 56, -23, 52.5, 85, -24, 4.6), 4)     // rebordo lateral da órbita
      f = smin(f, sdEllipsoid(x, y, z, 53, 68, -37, 5, 21, 17), 5)            // parede lateral da órbita
      f = smin(f, sdCapsule(x, y, z, 52, 50, -29, 66, 51, -60, 4.0), 3)       // arco zigomático
      f = smin(f, sdCapsule(x, y, z, 66, 51, -60, 62, 53, -88, 4.2), 3)
      f = smin(f, sdEllipsoid(x, y, z, 0, 23, -9, 18, 9, 9.5), 5)             // pré-maxila, sob o nariz
      f = smin(f, sdEllipsoid(x, y, z, 0, 54, -52, 26, 20, 28), 8)            // esfenoide: liga face e base
      f = smin(f, sdEllipsoid(x, y, z, 30, 62, -54, 22, 26, 24), 8)           // asa maior, fundo da fossa temporal
      // Maxila alveolar e palato, no referencial da arcada.
      const ya = y * COS_T + z * SIN_T, za = -y * SIN_T + z * COS_T
      if (ya < 46 && za > -78) {
        let a = sdSockets(sockets, x, ya, za)
        a = smin(a, sdEllipsoid(x, ya, za, 0, 22, -31, 25, 7.5, 29), 4)       // palato duro
        a = smin(a, sdEllipsoid(x, ya, za, 23, 27, -38, 10.5, 12, 21), 5)     // túber e base do processo alveolar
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

const MANDIBLE_BODY = [[0, -8.5], [9, -10.5], [17, -15.5], [23, -25], [28, -36], [33, -48], [38.5, -59], [44.5, -69]]
/** Contorno do ramo, visto de lado: [z, y]. Do gônio sobe ao côndilo, desce na incisura e sobe ao coronoide. */
const RAMUS = [
  [-70, -24], [-74, -20], [-77, -10], [-81, 2], [-85, 14], [-88.5, 24], [-91.5, 31], [-91, 36.5], [-88, 39], [-85, 37.5],
  [-82.5, 31], [-79, 25.5], [-74, 23], [-69, 24.5], [-64.5, 29], [-61, 34.5], [-58.5, 38.5], [-56.5, 36], [-55, 29],
  [-53.5, 20], [-52, 10], [-50.5, 0], [-49, -9], [-50, -16], [-58, -21]
]

function makeMandibleSdf(layout) {
  const sockets = socketsFor(layout, 'lower')
  // Borda inferior: do mento (y −43) ao gônio (y −22).
  const lowerBorder = z => -43 + 21 * clamp((-4 - z) / 66, 0, 1)
  return function sdMandible(x, y, z) {
    x = Math.abs(x)
    let d = sdSockets(sockets, x, y, z)
    let body = 1e9
    for (let i = 0; i < MANDIBLE_BODY.length - 1; i++) {
      const a = MANDIBLE_BODY[i], b = MANDIBLE_BODY[i + 1]
      body = Math.min(body, sdOvalSegment(x, y, z, a[0], lowerBorder(a[1]) + 9.5, a[1], b[0], lowerBorder(b[1]) + 9.5, b[1], 6.2, 9.5))
    }
    d = smin(d, body, 5)
    d = smin(d, sdEllipsoid(x, y, z, 0, -35.5, -7, 11, 8, 6.5), 5)          // protuberância mentual
    if (z < -40 && x > 28) {
      // Ramo: contorno lateral extrudado, mais fino que o corpo.
      const plane = 47.5 + 0.045 * (y + 22)
      const wx = sdPolygon(z, y, RAMUS) + 1.2, wy = Math.abs(x - plane) - 0.9
      const ramus = Math.min(Math.max(wx, wy), 0) + Math.hypot(Math.max(wx, 0), Math.max(wy, 0)) - 2.6
      d = smin(d, ramus, 6)
      d = smin(d, sdOvalSegment(x, y, z, 37, -13, -55, 46, 10, -55, 3.2, 5), 5)  // linha oblíqua, do corpo ao coronoide
      d = smin(d, sdEllipsoid(x, y, z, 50, 35.5, -88, 10, 5.2, 5.2), 3)          // côndilo
    }
    return d
  }
}

/* --- Surface nets ------------------------------------------------------------ */

/**
 * Malha do nível zero de `sdf` numa grade de passo `h`. Aproveita a simetria
 * em X: amostra só x ≥ 0 (com uma camada de células centrada em x = 0, cujos
 * vértices caem no plano de simetria) e espelha.
 */
function surfaceNets(sdf, box, h) {
  const nx = Math.ceil(box.x1 / h + 0.5), ny = Math.ceil((box.y1 - box.y0) / h), nz = Math.ceil((box.z1 - box.z0) / h)
  const sx = nx + 1, sy = ny + 1, sz = nz + 1
  const val = new Float32Array(sx * sy * sz)
  for (let k = 0, n = 0; k < sz; k++) {
    const z = box.z0 + k * h
    for (let j = 0; j < sy; j++) {
      const y = box.y0 + j * h
      for (let i = 0; i < sx; i++, n++) val[n] = sdf((i - 0.5) * h, y, z)
    }
  }
  const cellIndex = new Int32Array(nx * ny * nz).fill(-1)
  const pos = []
  const corner = new Float32Array(8)
  const EDGES = [[0, 1], [2, 3], [4, 5], [6, 7], [0, 2], [1, 3], [4, 6], [5, 7], [0, 4], [1, 5], [2, 6], [3, 7]]
  for (let k = 0; k < nz; k++) {
    for (let j = 0; j < ny; j++) {
      for (let i = 0; i < nx; i++) {
        let mask = 0
        for (let c = 0; c < 8; c++) {
          const v = val[(i + (c & 1)) + sx * ((j + ((c >> 1) & 1)) + sy * (k + ((c >> 2) & 1)))]
          corner[c] = v
          if (v < 0) mask |= 1 << c
        }
        if (mask === 0 || mask === 255) continue
        let ex = 0, ey = 0, ez = 0, count = 0
        for (const [a, b] of EDGES) {
          if ((corner[a] < 0) === (corner[b] < 0)) continue
          const t = corner[a] / (corner[a] - corner[b])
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
  const idx = []
  const cellAt = (i, j, k) => cellIndex[i + nx * (j + ny * k)]
  for (let k = 0; k < nz; k++) {
    for (let j = 0; j < ny; j++) {
      for (let i = 0; i < nx; i++) {
        const v0 = val[i + sx * (j + sy * k)]
        // Aresta em X (entre as células vizinhas em Y e Z).
        if (j > 0 && k > 0 && (v0 < 0) !== (val[i + 1 + sx * (j + sy * k)] < 0)) {
          const a = cellAt(i, j - 1, k - 1), b = cellAt(i, j, k - 1), c = cellAt(i, j, k), e = cellAt(i, j - 1, k)
          if (v0 < 0) idx.push(a, b, c, a, c, e); else idx.push(a, c, b, a, e, c)
        }
        // Aresta em Y.
        if (i > 0 && k > 0 && (v0 < 0) !== (val[i + sx * (j + 1 + sy * k)] < 0)) {
          const a = cellAt(i - 1, j, k - 1), b = cellAt(i, j, k - 1), c = cellAt(i, j, k), e = cellAt(i - 1, j, k)
          if (v0 < 0) idx.push(a, c, b, a, e, c); else idx.push(a, b, c, a, c, e)
        }
        // Aresta em Z.
        if (i > 0 && j > 0 && (v0 < 0) !== (val[i + sx * (j + sy * (k + 1))] < 0)) {
          const a = cellAt(i - 1, j - 1, k), b = cellAt(i, j - 1, k), c = cellAt(i, j, k), e = cellAt(i - 1, j, k)
          if (v0 < 0) idx.push(a, b, c, a, c, e); else idx.push(a, c, b, a, e, c)
        }
      }
    }
  }
  // Espelha: vértices no plano de simetria são compartilhados.
  const half = pos.length / 3
  const mirror = new Int32Array(half)
  const positions = pos.slice()
  for (let v = 0; v < half; v++) {
    if (Math.abs(pos[v * 3]) < h * 1e-3) { positions[v * 3] = 0; mirror[v] = v } else {
      mirror[v] = positions.length / 3
      positions.push(-pos[v * 3], pos[v * 3 + 1], pos[v * 3 + 2])
    }
  }
  const indices = new Uint32Array(idx.length * 2)
  indices.set(idx)
  for (let t = 0; t < idx.length; t += 3) {
    indices[idx.length + t] = mirror[idx[t]]
    indices[idx.length + t + 1] = mirror[idx[t + 2]]
    indices[idx.length + t + 2] = mirror[idx[t + 1]]
  }
  const P = new Float32Array(positions)
  // Normais pelo gradiente do campo: sombreado liso mesmo com a grade grossa.
  const N = new Float32Array(P.length), e = 0.7
  for (let v = 0; v < P.length; v += 3) {
    const x = P[v], y = P[v + 1], z = P[v + 2]
    const gx = sdf(x + e, y, z) - sdf(x - e, y, z), gy = sdf(x, y + e, z) - sdf(x, y - e, z), gz = sdf(x, y, z + e) - sdf(x, y, z - e)
    const l = Math.hypot(gx, gy, gz) || 1
    N[v] = gx / l; N[v + 1] = gy / l; N[v + 2] = gz / l
  }
  // Confere a orientação pelo volume e inverte tudo se preciso.
  const fixed = finishMesh(P, indices)
  return { positions: P, indices: fixed.indices, normals: N }
}

const SKULL_BOX = { x1: 78, y0: 6, y1: 172, z0: -194, z1: 10 }
const MANDIBLE_BOX = { x1: 64, y0: -48, y1: 44, z0: -100, z1: 10 }

function buildSkullMesh(layout, h = 2.0) { return surfaceNets(makeSkullSdf(layout), SKULL_BOX, h) }
function buildMandibleMesh(layout, h = 1.6) { return surfaceNets(makeMandibleSdf(layout), MANDIBLE_BOX, h) }
