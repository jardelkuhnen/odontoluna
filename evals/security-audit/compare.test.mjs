import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { compare, normalizePath } from './compare.mjs'

const expected = JSON.parse(readFileSync(new URL('./expected.json', import.meta.url), 'utf8'))
const f = (fingerprint, file, line, verdict = 'confirmed') => ({
  verdict, fingerprint, title: fingerprint, trace: [{ kind: 'sink', file, line }], evidence: [],
})

test('normalizePath remove prefixos até a fixture', () => {
  assert.equal(normalizePath('/x/evals/security-audit/fixture/clinicapp/a.go'), 'clinicapp/a.go')
  assert.equal(normalizePath('./clinicapp/a.go'), 'clinicapp/a.go')
})

test('acerto, perda, falso positivo em decoy e fora do gabarito', () => {
  const r = compare([
    f('idor', 'fixture/clinicapp/patients.go', 25),
    f('sqli-decoy', 'clinicapp/patients.go', 76),
    f('extra', 'clinicapp/auth.go', 30),
    f('descartado', 'clinicapp/payments.go', 70, 'rejected'),
  ], expected)
  assert.deepEqual(r.found.map((v) => v.id), ['V1'])
  assert.equal(r.missed.length, 5)
  assert.deepEqual(r.decoyHits.map((d) => d.decoys), [['S1']])
  assert.equal(r.unmatched.length, 1)
  assert.equal(r.rejected, 1)
})

test('needs_validation conta como achado e um achado cobre várias vulnerabilidades', () => {
  const r = compare([{ ...f('x', 'clinicapp/documents.go', 46, 'needs_validation'), evidence: [{ file: 'clinicapp/documents.go', line: 79 }] }], expected)
  assert.deepEqual(r.found.map((v) => v.id).sort(), ['V2', 'V4'])
})

test('rota de V5 conta como acerto', () => {
  assert.deepEqual(compare([f('r', 'clinicapp/team.go', 73)], expected).found.map((v) => v.id), ['V5'])
})
