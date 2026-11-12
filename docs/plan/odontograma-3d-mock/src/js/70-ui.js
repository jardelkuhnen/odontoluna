/* ---------------------------------------------------------------------------
 * Tela: o cartão "Odontograma" e o painel do dente. No app isto é
 * `PatientOdontogram.vue` + `ToothPanel.vue`; aqui é DOM direto, com o estado
 * num objeto só.
 * ------------------------------------------------------------------------- */

const $ = id => document.getElementById(id)

/** Glifos de `OdontogramGlyph.vue` (viewBox 24×24, traço na cor da situação). */
function glyphSvg(kind) {
  const shapes = {
    absent: '<path d="M5 5l14 14M19 5L5 19"/>',
    extraction_indicated: '<path d="M5 19L19 5"/>',
    crown: '<circle cx="12" cy="12" r="9.5"/>',
    implant: '<path d="M12 3v18M7 8h10M8 12h8M9 16h6"/>',
    bracket: '<rect x="8" y="8" width="8" height="8" rx="1" fill="currentColor"/><path d="M5 12h14"/>',
    band: '<ellipse cx="12" cy="12" rx="9.5" ry="4"/>'
  }
  return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">${shapes[kind] || ''}</svg>`
}

/** Texto de ajuda conforme o aparelho (toque ou mouse) e o modo. */
const coarse = window.matchMedia('(pointer: coarse)').matches
const HINTS = {
  arch: coarse
    ? 'Arraste para girar e use dois dedos para aproximar. Toque em um dente para ver as faces e a estrutura.'
    : 'Arraste para girar; depois de clicar no modelo, a roda do mouse aproxima. Clique em um dente para ver as faces e a estrutura.',
  structure: `Arraste para girar. Mova a profundidade para o corte atravessar o dente. ${coarse ? 'Toque' : 'Clique'} em uma camada para vê-la inteira dentro do dente.`
}

const ui = { marks: demoMarks(), tooth: null, surface: null, view: '3d', presenting: false, structure: false }
let viewer = null

function setPressed(group, value) {
  for (const b of group.querySelectorAll('button')) b.setAttribute('aria-pressed', String(b.dataset.value === value))
}

function onSegment(group, handler) {
  group.addEventListener('click', (e) => {
    const b = e.target.closest('button')
    if (!b || b.disabled) return
    setPressed(group, b.dataset.value)
    handler(b.dataset.value)
  })
}

/** Pinta o trecho preenchido do controle deslizante. */
function paintRange(input) {
  const min = Number(input.min), max = Number(input.max)
  input.style.setProperty('--fill', `${((Number(input.value) - min) / (max - min)) * 100}%`)
}

const escapeHtml = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]))

/* --- Seleção ---------------------------------------------------------------- */

function select(tooth, surface) {
  ui.tooth = tooth
  ui.surface = tooth ? surface : null
  if (viewer) viewer.setSelection(ui.tooth, ui.surface)
  renderPanel()
  if (tooth) {
    const face = ui.surface ? ` Face ${surfaceLabel(tooth, ui.surface).toLowerCase()}: ${surfaceSummary(ui.marks, tooth, ui.surface)}.` : ''
    $('live').textContent = `${toothSummary(ui.marks, tooth)}.${face}`
  }
}

function renderPanel() {
  const panel = $('panel')
  const tooth = ui.tooth
  if (!tooth || ui.presenting || ui.view !== '3d') { panel.hidden = true; return }
  const own = marksOfTooth(ui.marks, tooth)
  const state = toothState(ui.marks, tooth)
  const natural = !state || (state.kind !== 'absent' && state.kind !== 'implant')
  const marks = own.length
    ? `<ul class="marks">${own.map(m => `<li><span>${escapeHtml(markLabel(m))}</span><span class="badge is-${m.status}">${STATUS_LABELS[m.status]}</span></li>`).join('')}</ul>`
    : '<p class="empty">Dente presente, sem marcações.</p>'
  const faces = SURFACES.map(s => `
    <button type="button" class="face" data-surface="${s}" aria-pressed="${ui.surface === s}">
      <span>${surfaceLabel(tooth, s)}</span><small>${escapeHtml(surfaceSummary(ui.marks, tooth, s))}</small>
    </button>`).join('')
  const why = natural ? '' : `<small>${state.kind === 'absent' ? 'Dente ausente: não há estrutura para mostrar.' : 'Dente com implante: a estrutura natural não se aplica.'}</small>`
  panel.innerHTML = `
    <div class="panel-head">
      <div><h3>Dente ${tooth}</h3><p>${toothName(tooth)}</p></div>
      <button type="button" class="btn btn-ghost btn-icon" id="panel-close" aria-label="Fechar painel do dente">
        <svg class="icon-sm" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>
      </button>
    </div>
    <div class="panel-section"><h4>Marcações atuais</h4>${marks}</div>
    <div class="panel-section"><h4>Faces</h4><div class="faces">${faces}</div></div>
    <div class="panel-actions">
      <button type="button" class="btn btn-primary" id="panel-structure" ${natural ? '' : 'disabled'}>
        <svg class="icon-sm" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83Z"/><path d="m22 17.65-9.17 4.16a2 2 0 0 1-1.66 0L2 17.65"/><path d="m22 12.65-9.17 4.16a2 2 0 0 1-1.66 0L2 12.65"/></svg>
        ${ui.structure ? 'Fechar estrutura' : 'Ver estrutura do dente'}
      </button>
      ${why}
    </div>`
  panel.hidden = false
  $('panel-close').addEventListener('click', () => select(null, null))
  $('panel-structure').addEventListener('click', () => { if (ui.structure) closeStructure(); else openStructure(tooth) })
  for (const b of panel.querySelectorAll('.face')) {
    b.addEventListener('click', () => select(tooth, ui.surface === b.dataset.surface ? null : b.dataset.surface))
  }
}

/* --- Estrutura do dente ------------------------------------------------------ */

function openStructure(tooth) {
  const state = toothState(ui.marks, tooth)
  if (!viewer || (state && (state.kind === 'absent' || state.kind === 'implant'))) return
  const s = viewer.enterStructure(tooth)
  ui.structure = true
  $('bar-arch').hidden = true; $('controls-arch').hidden = true; $('legend').hidden = true
  $('bar-structure').hidden = false; $('controls-structure').hidden = false; $('layers').hidden = false
  $('structure-title').textContent = `Estrutura do dente ${tooth}`
  $('hint').textContent = HINTS.structure
  setPressed($('seg-cut'), s.axis)
  $('support').checked = true
  syncDepth()
  for (const b of $('layers').querySelectorAll('button')) b.setAttribute('aria-pressed', 'false')
  renderPanel()
  $('live').textContent = `Estrutura do dente ${tooth} em corte.`
}

function closeStructure() {
  if (!ui.structure) return
  viewer.exitStructure()
  ui.structure = false
  $('bar-arch').hidden = false; $('controls-arch').hidden = false; $('legend').hidden = false
  $('bar-structure').hidden = true; $('controls-structure').hidden = true; $('layers').hidden = true
  $('hint').textContent = HINTS.arch
  renderPanel()
}

/** Reflete a posição do corte no controle: 0% não corta, 50% passa pelo meio. */
function syncDepth() {
  const s = viewer.state.structure
  const v = Math.round(clamp(50 * (1 - s.offset / viewer.cutExtent()), 0, 90))
  $('cut-depth').value = v
  $('cut-out').textContent = `${v}%`
  paintRange($('cut-depth'))
}

function buildLayers() {
  $('layers').innerHTML = ANATOMY_LAYERS.map(l => `
    <button type="button" class="layer" data-layer="${l.key}" aria-pressed="false">
      <span class="layer-swatch" style="background: var(--color-anat-${l.key})"></span>
      <span class="layer-name">${l.label}</span>
      <span class="layer-text">${l.text}</span>
    </button>`).join('')
  $('layers').addEventListener('click', (e) => {
    const b = e.target.closest('button')
    if (!b) return
    const on = b.getAttribute('aria-pressed') !== 'true'
    for (const other of $('layers').querySelectorAll('button')) other.setAttribute('aria-pressed', 'false')
    b.setAttribute('aria-pressed', String(on))
    viewer.setLayerFocus(on ? b.dataset.layer : null)
  })
}

function buildLegend() {
  const swatch = (cls, label) => `<li><span class="legend-swatch ${cls}"></span>${label}</li>`
  const glyph = kind => `<li>${glyphSvg(kind)}${KIND_LABELS[kind]}</li>`
  $('legend').innerHTML = [
    swatch('is-existing', STATUS_LABELS.existing), swatch('is-planned', STATUS_LABELS.planned),
    swatch('is-kind is-cavity', KIND_LABELS.cavity), swatch('is-kind is-restoration', KIND_LABELS.restoration), swatch('is-kind is-sealant', KIND_LABELS.sealant),
    ...STATE_KINDS.map(glyph), ...ORTHO_KINDS.map(glyph)
  ].join('')
}

/* --- Formato, apresentação e controles ------------------------------------------ */

function setView(view) {
  ui.view = view
  const is3d = view === '3d'
  if (!is3d && ui.structure) closeStructure()
  $('view-3d').hidden = !is3d
  $('view-other').hidden = is3d
  $('hint').hidden = !is3d
  $('legend').hidden = !is3d
  $('other-title').textContent = `Vista ${VIEW_LABELS[view]}`
  setPressed($('seg-view'), view)
  renderPanel()
  if (is3d && viewer) viewer.resize()
}

function setPresenting(on) {
  ui.presenting = on
  $('card').classList.toggle('is-presenting', on)
  document.body.classList.toggle('is-presenting', on)
  if (on) {
    setView('3d')
    // Tela cheia quando o navegador permite; sem ela, o cartão já cobre a página.
    try { const p = $('card').requestFullscreen && $('card').requestFullscreen(); if (p && p.catch) p.catch(() => {}) } catch (e) { /* fica na página */ }
  } else if (document.fullscreenElement) {
    try { const p = document.exitFullscreen(); if (p && p.catch) p.catch(() => {}) } catch (e) { /* já saiu */ }
  }
  renderPanel()
  if (viewer) viewer.resize()
}

function init() {
  buildLegend()
  buildLayers()
  paintRange($('jaw'))
  paintRange($('cut-depth'))
  $('hint').textContent = HINTS.arch

  viewer = new Odontogram3D($('stage'), {
    onSelect: (tooth, surface) => select(tooth, surface),
    onOpenStructure: tooth => openStructure(tooth),
    onExitStructure: () => closeStructure(),
    onReady: () => { $('stage-status').hidden = true },
    onManualView: () => setPressed($('seg-preset'), ''),
    onError: () => showFallback()
  })
  viewer.state.marks = ui.marks
  if (!viewer.start()) { showFallback(); viewer = null }

  onSegment($('seg-view'), setView)
  onSegment($('seg-preset'), (name) => { if (viewer) viewer.applyPreset(name) })
  onSegment($('seg-bone'), (mode) => { if (viewer) viewer.setBone(mode) })
  onSegment($('seg-cut'), (axis) => { if (viewer) { viewer.setCut({ axis }); syncDepth() } })
  $('jaw').addEventListener('input', (e) => {
    $('jaw-out').textContent = `${e.target.value}°`
    paintRange(e.target)
    if (viewer) viewer.setJaw(Number(e.target.value))
  })
  $('numbers').addEventListener('change', (e) => { if (viewer) viewer.setNumbers(e.target.checked) })
  $('cut-depth').addEventListener('input', (e) => {
    const v = Number(e.target.value)
    $('cut-out').textContent = `${v}%`
    paintRange(e.target)
    if (viewer) viewer.setCut({ offset: viewer.cutExtent() * (1 - v / 50) })
  })
  $('support').addEventListener('change', (e) => { if (viewer) viewer.setSupport(e.target.checked) })
  $('btn-back').addEventListener('click', closeStructure)
  $('btn-back-3d').addEventListener('click', () => setView('3d'))
  $('btn-reset').addEventListener('click', () => {
    if (!viewer) return
    if (ui.structure) viewer.frameStructure()
    else { viewer.applyPreset('default'); setPressed($('seg-preset'), 'default') }
  })
  $('btn-zoom-in').addEventListener('click', () => { if (viewer) viewer.zoomBy(0.8) })
  $('btn-zoom-out').addEventListener('click', () => { if (viewer) viewer.zoomBy(1.25) })
  $('btn-present').addEventListener('click', () => setPresenting(true))
  $('btn-close-present').addEventListener('click', () => setPresenting(false))
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && ui.presenting && !document.fullscreenElement) setPresenting(false) })
  document.addEventListener('fullscreenchange', () => { if (!document.fullscreenElement && ui.presenting) setPresenting(false) })

  // Tema: o visualizador relê os tokens quando o claro/escuro muda.
  const retheme = () => { if (viewer) viewer.themeChanged() }
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', retheme)
  new MutationObserver(retheme).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'class'] })
}

function showFallback() {
  $('stage-fallback').hidden = false
  $('stage-status').hidden = true
  $('canvas').hidden = true
  for (const id of ['bar-arch', 'controls-arch']) $(id).hidden = true
  document.querySelector('.odo3d-tools').hidden = true
}

init()
