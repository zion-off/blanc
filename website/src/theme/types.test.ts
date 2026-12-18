import { describe, expect, it } from 'vitest'
import { DEFAULT_PREFERENCE, parseThemePreference } from './types.ts'

describe('parseThemePreference', () => {
  it('accepts the three preferences', () => {
    expect(parseThemePreference('light')).toBe('light')
    expect(parseThemePreference('dark')).toBe('dark')
    expect(parseThemePreference('system')).toBe('system')
  })

  it('falls back to the default for anything else', () => {
    expect(parseThemePreference(null)).toBe(DEFAULT_PREFERENCE)
    expect(parseThemePreference('sepia')).toBe(DEFAULT_PREFERENCE)
  })
})
