import { describe, expect, it } from 'vitest'
import { classifyHref } from './href.ts'

describe('classifyHref', () => {
  it('treats absolute paths as internal', () => {
    expect(classifyHref('/users/hooks#events')).toBe('internal')
  })

  it('treats a fragment as an anchor', () => {
    expect(classifyHref('#errors')).toBe('anchor')
  })

  it('treats full URLs and protocol-relative URLs as external', () => {
    expect(classifyHref('https://example.com')).toBe('external')
    expect(classifyHref('//example.com/a')).toBe('external')
  })
})
