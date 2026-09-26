import { describe, expect, it } from 'vitest'
import { roleAccentColor, roleToUiColor, type SemanticRole } from '~/utils/semantic'

describe('roleToUiColor', () => {
  it.each<[SemanticRole, string]>([
    ['primary', 'primary'],
    ['success', 'success'],
    ['info', 'info'],
    ['warning', 'warning'],
    ['danger', 'error'],
    ['neutral', 'neutral']
  ])('%s → %s', (role, expected) => {
    expect(roleToUiColor(role)).toBe(expected)
  })
})

describe('roleAccentColor', () => {
  it.each<[SemanticRole, string]>([
    ['primary', 'var(--color-primary)'],
    ['success', 'var(--color-success-accent)'],
    ['info', 'var(--color-info-accent)'],
    ['warning', 'var(--color-warning-accent)'],
    ['danger', 'var(--color-danger-accent)'],
    ['neutral', 'var(--color-text-muted)']
  ])('%s → %s', (role, expected) => {
    expect(roleAccentColor(role)).toBe(expected)
  })
})
