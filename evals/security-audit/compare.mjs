#!/usr/bin/env node
// Compara o findings.json da skill security-audit com o gabarito (expected.json).
// Uso: node compare.mjs <findings.json> [expected.json] [--json <saida.json>]
// Sai com 0 sempre que conseguiu comparar; o resultado vai no relatório.
import { readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))

// Normaliza o caminho do achado para ficar relativo à fixture
// ("evals/.../fixture/clinicapp/x.go", "./clinicapp/x.go" ou "clinicapp/x.go").
export function normalizePath(p) {
  const i = p.lastIndexOf('fixture/')
  return (i >= 0 ? p.slice(i + 'fixture/'.length) : p).replace(/^\.\//, '')
}

// Pontos de código citados por um achado (trace + evidence).
export function points(finding) {
  return [...(finding.trace ?? []), ...(finding.evidence ?? [])].map((x) => ({
    file: normalizePath(x.file),
    line: x.line,
  }))
}

const inside = (pt, loc) => pt.file === loc.file && pt.line >= loc.start && pt.line <= loc.end
const hits = (finding, item) => points(finding).some((pt) => item.locations.some((l) => inside(pt, l)))

export function compare(findings, expected) {
  // "rejected" é candidato descartado pela própria skill: não conta como achado.
  const reported = findings.filter((f) => f.verdict !== 'rejected')
  const rejected = findings.length - reported.length
  const matchedBy = new Map() // id da vulnerabilidade -> achados
  const unmatched = []
  const decoyHits = []
  for (const f of reported) {
    const vuln = expected.vulnerabilities.filter((v) => hits(f, v))
    const decoy = expected.safe_decoys.filter((d) => hits(f, d))
    for (const v of vuln) matchedBy.set(v.id, [...(matchedBy.get(v.id) ?? []), f])
    // Um achado que cai numa vulnerabilidade real não é falso positivo,
    // mesmo que o intervalo encoste num trecho seguro.
    if (vuln.length === 0) {
      if (decoy.length) decoyHits.push({ finding: f, decoys: decoy.map((d) => d.id) })
      else unmatched.push(f)
    }
  }
  const found = expected.vulnerabilities.filter((v) => matchedBy.has(v.id))
  const missed = expected.vulnerabilities.filter((v) => !matchedBy.has(v.id))
  return { reported, rejected, matchedBy, found, missed, decoyHits, unmatched }
}

const label = (f) => `${f.fingerprint} [${f.verdict}] ${f.title}`

export function render(r, expected) {
  const total = expected.vulnerabilities.length
  const fp = r.decoyHits.length + r.unmatched.length
  const out = []
  out.push('# Resultado do eval security-audit', '')
  out.push(`- Encontradas: **${r.found.length}/${total}** (${Math.round((100 * r.found.length) / total)}%)`)
  out.push(`- Falsos positivos: **${fp}** (${r.decoyHits.length} em trechos seguros, ${r.unmatched.length} fora do gabarito)`)
  out.push(`- Não encontradas: **${r.missed.length}**`)
  out.push(`- Achados reportados: ${r.reported.length} (descartados pela skill como rejected: ${r.rejected})`, '')
  out.push('## Encontradas')
  for (const v of r.found) out.push(`- ${v.id} ${v.class}: ${r.matchedBy.get(v.id).map((f) => f.fingerprint).join(', ')}`)
  if (!r.found.length) out.push('- nenhuma')
  out.push('', '## Não encontradas')
  for (const v of r.missed) out.push(`- ${v.id} ${v.class}: ${v.title} (${v.locations[0].file}:${v.locations[0].start})`)
  if (!r.missed.length) out.push('- nenhuma')
  out.push('', '## Falsos positivos')
  for (const d of r.decoyHits) out.push(`- trecho seguro ${d.decoys.join(',')}: ${label(d.finding)}`)
  for (const f of r.unmatched) out.push(`- fora do gabarito: ${label(f)}`)
  if (!fp) out.push('- nenhum')
  return out.join('\n') + '\n'
}

function main() {
  const args = process.argv.slice(2)
  const ji = args.indexOf('--json')
  const jsonOut = ji >= 0 ? args.splice(ji, 2)[1] : undefined
  const [findingsPath, expectedPath = join(here, 'expected.json')] = args
  if (!findingsPath) {
    console.error('uso: node compare.mjs <findings.json> [expected.json] [--json <saida.json>]')
    process.exit(2)
  }
  const findings = JSON.parse(readFileSync(findingsPath, 'utf8'))
  if (!Array.isArray(findings)) {
    console.error('findings.json deve ser um array (ver report-schema.json da skill)')
    process.exit(2)
  }
  const expected = JSON.parse(readFileSync(expectedPath, 'utf8'))
  const r = compare(findings, expected)
  process.stdout.write(render(r, expected))
  if (jsonOut) {
    writeFileSync(jsonOut, JSON.stringify({
      expected: expected.vulnerabilities.length,
      found: r.found.map((v) => v.id),
      missed: r.missed.map((v) => v.id),
      false_positives: [...r.decoyHits.map((d) => d.finding.fingerprint), ...r.unmatched.map((f) => f.fingerprint)],
    }, null, 2) + '\n')
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) main()
