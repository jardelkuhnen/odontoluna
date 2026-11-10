/* ---------------------------------------------------------------------------
 * Estrutura do dente para a vista de corte: camadas aninhadas como sólidos
 * fechados (esmalte ⊃ dentina ⊃ polpa; cemento ⊃ dentina; ligamento, osso e
 * gengiva em volta da raiz). O corte é um plano; cada camada ganha a sua
 * "tampa" colorida pelo stencil, da mais externa para a mais interna.
 * ------------------------------------------------------------------------- */

const ENAMEL_MM = { molar: 1.5, premolar: 1.3, canine: 1.15, incisor: 0.95 }

const ANATOMY_LAYERS = [
  { key: 'enamel', label: 'Esmalte', text: 'Camada externa da coroa. É o tecido mais duro do corpo.' },
  { key: 'dentin', label: 'Dentina', text: 'Forma o corpo do dente, sob o esmalte e o cemento.' },
  { key: 'pulp', label: 'Polpa', text: 'Câmara pulpar e canais radiculares, com nervos e vasos.' },
  { key: 'cementum', label: 'Cemento', text: 'Reveste a raiz e ancora as fibras do ligamento.' },
  { key: 'ligament', label: 'Ligamento periodontal', text: 'Fibras que prendem a raiz ao osso.' },
  { key: 'bone', label: 'Osso alveolar', text: 'Sustenta o dente. O alvéolo acompanha a forma da raiz.' },
  { key: 'gum', label: 'Gengiva', text: 'Recobre o osso e sela o colo do dente.' }
]
/** Ordem das tampas: de fora para dentro, a de dentro pinta por cima. */
const CAP_ORDER = ['gum', 'bone', 'ligament', 'cementum', 'enamel', 'dentin', 'pulp']
const SUPPORT_LAYERS = ['gum', 'bone', 'ligament']

/** Bloco de osso alveolar e gengiva em volta da raiz, com as faces proximais cortadas retas. */
function buildSupport(spec) {
  const X = spec.MD / 2 + 2.3
  const Zb = spec.BL / 2 + 2.5, Zg = Zb + 1.7
  const maxLen = Math.max(...spec.roots.map(r => r.len))
  const yBot = -(maxLen + 3.4)
  // A crista óssea fica ~2 mm abaixo do colo e sobe um pouco no septo interdental.
  const crest = x => -1.9 + 0.9 * smoothstep(spec.cMD / 2, X, x)
  // A margem gengival cobre o colo; a papila sobe entre os dentes.
  const margin = x => 1.15 + 1.5 * smoothstep(spec.cMD / 2 * 0.9, X, x)
  const sdBone = (x, y, z) => {
    x = Math.abs(x); z = Math.abs(z)
    const c = crest(x)
    let d = smax(y - c, z - (Zb + 0.04 * (c - y)), 1.5)
    d = Math.max(d, yBot - y)
    return Math.max(d, x - X)
  }
  const gumBottom = -10.5
  const sdGum = (x, y, z) => {
    x = Math.abs(x); z = Math.abs(z)
    const m = margin(x)
    let d = smax(y - m, z - (Zg + 0.04 * (m - y)), 2.4)
    d = smax(d, gumBottom - y, 0.8)
    return Math.max(d, x - (X - 0.06))
  }
  const h = 0.45
  const bone = surfaceNets(sdBone, { x1: X + 1, y0: yBot - 1, y1: 1, z0: -(Zb + 1.5), z1: Zb + 1.5 }, h)
  const gum = surfaceNets(sdGum, { x1: X + 1, y0: gumBottom - 1.5, y1: 4.6, z0: -(Zg + 1.5), z1: Zg + 1.5 }, h)
  return { bone, gum, extent: { x: X, z: Zg, yBot } }
}

/** Todas as camadas de um dente, no referencial local (coroa em +Y). */
function buildAnatomy(spec) {
  const d = DETAIL.close
  const posterior = !!spec.cusps, molar = spec.cls === 'molar'
  const enamel = buildCrown(spec, d)
  const cementum = buildRootsMesh(spec, d)
  const dentin = mergeMeshes([buildCrown(spec, d, ENAMEL_MM[spec.cls]), buildRootsMesh(spec, d, { grow: -0.3 })])
  // Polpa: a câmara repete a coroa em miniatura (os cornos pulpares seguem as cúspides).
  const floor = spec.trunk ? -Math.min(2.4, spec.trunk * 0.5) : -1.4
  const roof = spec.CH * (posterior ? 0.5 : 0.62)
  const kx = molar ? 0.5 : 0.38, kz = posterior ? 0.5 : 0.36
  const chamber = mapMesh(enamel, (x, y, z) => [x * kx, floor + (y / spec.CH) * (roof - floor), z * kz])
  const canals = spec.roots.map(r => buildRootTube(r, d, { canal: true, yTop: floor + 0.7, w1: 0.94 }))
  const pulp = mergeMeshes([chamber, ...canals])
  const ligament = buildRootsMesh(spec, d, { grow: 0.34 })
  const support = buildSupport(spec)
  const maxLen = Math.max(...spec.roots.map(r => r.len))
  return {
    meshes: { enamel, cementum, dentin, pulp, ligament, bone: support.bone, gum: support.gum },
    extent: support.extent,
    centerY: (spec.CH - maxLen) / 2,
    radius: (spec.CH + maxLen) / 2 + 4.5
  }
}

/** Corte que melhor mostra cada dente: plano e posição (mm) ao longo da normal. */
function defaultCut(tooth) {
  const spec = specOf(tooth)
  if (spec.cls === 'molar') return { axis: 'md', offset: isUpper(tooth) ? 2.4 : 0 }
  return { axis: 'vl', offset: 0 }
}

/**
 * Quadrilátero do plano de corte em coordenadas do mundo, grande o bastante
 * para cobrir o dente, com os eixos usados na textura do osso.
 */
function cutQuad(axis, offset, centerY, size) {
  const n = axis === 'md' ? [0, 0, 1] : [1, 0, 0]
  const u = axis === 'md' ? [1, 0, 0] : [0, 0, 1]
  const v = [0, 1, 0]
  const c = [n[0] * offset, centerY, n[2] * offset]
  const corner = (a, b) => [c[0] + u[0] * a * size + v[0] * b * size, c[1] + u[1] * a * size + v[1] * b * size, c[2] + u[2] * a * size + v[2] * b * size]
  const p = [corner(-1, -1), corner(1, -1), corner(1, 1), corner(-1, -1), corner(1, 1), corner(-1, 1)]
  return { vertices: new Float32Array(p.flat()), u, v, plane: [n[0], n[1], n[2], -offset] }
}
