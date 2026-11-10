// Junta src/page.html + styles.css + js/*.js num único dist/index.html.
const fs = require('fs'), path = require('path')
const src = path.join(__dirname, 'src')
const js = fs.readdirSync(path.join(src, 'js')).filter(f => f.endsWith('.js')).sort()
  .map(f => fs.readFileSync(path.join(src, 'js', f), 'utf8')).join('\n')
const debug = process.argv.includes('--debug') ? '\nwindow.__odonto = { ui, get viewer() { return viewer }, screenOf(tooth) { const t = viewer.byTooth.get(tooth); const p = viewer.project(M4.point(t.model, [0, t.spec.CH * 0.5, t.spec.BL / 2])); const r = viewer.canvas.getBoundingClientRect(); return [p.x + r.left, p.y + r.top] } }\n' : ''
const css = fs.readFileSync(path.join(src, 'styles.css'), 'utf8')
const html = fs.readFileSync(path.join(src, 'page.html'), 'utf8')
  .replace('/*__CSS__*/', () => css).replace('/*__JS__*/', () => js + debug)
fs.mkdirSync(path.join(__dirname, 'dist'), { recursive: true })
fs.writeFileSync(path.join(__dirname, 'dist', 'index.html'), html)
console.log('dist/index.html', (html.length / 1024).toFixed(1) + ' KB')
