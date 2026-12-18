import { describe, expect, it } from 'vitest'
import { extractOutline } from './outline.ts'

describe('extractOutline', () => {
  it('skips the title and deeper headings', () => {
    const outline = extractOutline('# Title\n\n## A\n\n### B\n\n#### C\n')
    expect(outline.map((entry) => entry.text)).toEqual(['A', 'B'])
  })

  it('ignores hash lines inside code blocks', () => {
    const outline = extractOutline('## Real\n\n```\n## Not a heading\n```\n')
    expect(outline.map((entry) => entry.text)).toEqual(['Real'])
  })

  it('numbers repeated headings the way the renderer does', () => {
    const outline = extractOutline('## Same\n\n## Same\n')
    expect(outline.map((entry) => entry.id)).toEqual(['same', 'same-1'])
  })

  it('reads the text of inline code in a heading', () => {
    expect(extractOutline('## The `scratch_dir` option\n')[0]?.id).toBe('the-scratch_dir-option')
  })
})
