import { describe, expect, it } from 'vitest'
import { extractOutline } from '../docs/outline.ts'
import { loadSources } from '../docs/sources.ts'
import { renderDocument } from '../../plugins/search/renderDocument.ts'

describe('renderDocument', () => {
  it('gives sections the anchors that the site renders', () => {
    for (const source of loadSources()) {
      const { content } = renderDocument(source)
      for (const { id } of extractOutline(source.content)) {
        expect(content, source.path).toContain(`id="${id}"`)
      }
    }
  })

  it('takes the title from the front matter and leaves the page heading unanchored', () => {
    const { url, content } = renderDocument({
      path: '/repo/docs/sample.md',
      content: '---\ntitle: "A <sample>"\nsummary: s\nsection: developing\norder: 0\n---\n\n# Heading\n',
    })

    expect(url).toBe('/sample')
    expect(content).toContain('content="A <sample>"')
    expect(content).toContain('<h1>Heading</h1>')
  })
})
