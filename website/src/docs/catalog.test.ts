import { describe, expect, it } from 'vitest'
import { Catalog } from './catalog.ts'
import type { DocSource } from './types.ts'

interface Draft {
  readonly slug: string
  readonly title: string
  readonly section: string
  readonly order: number
  readonly body?: string
}

function source({ slug, title, section, order, body = '' }: Draft): DocSource {
  return {
    path: `../../../docs/${slug}.md`,
    content: `---\ntitle: ${title}\nsummary: About ${title}\nsection: ${section}\norder: ${order}\n---\n\n# ${title}\n\n${body}`,
  }
}

const SOURCES: readonly DocSource[] = [
  source({ slug: 'stores-page', title: 'Stores page', section: 'stores', order: 0 }),
  source({ slug: 'second', title: 'Second', section: 'getting-started', order: 2 }),
  source({ slug: 'first', title: 'First', section: 'getting-started', order: 1, body: '## Part one\n\n### Detail\n' }),
  source({ slug: 'guide', title: 'Guide', section: 'using-blanc', order: 0 }),
]

describe('Catalog', () => {
  const catalog = new Catalog(SOURCES)

  it('groups pages by section in the order the sections are defined', () => {
    expect(catalog.sections().map((group) => group.section)).toEqual([
      'getting-started',
      'using-blanc',
      'stores',
    ])
  })

  it('orders the pages of a section by their order', () => {
    const first = catalog.sections()[0]
    expect(first?.pages.map((page) => page.slug)).toEqual(['first', 'second'])
  })

  it('lists all pages in reading order', () => {
    expect(catalog.pages().map((page) => page.slug)).toEqual([
      'first',
      'second',
      'guide',
      'stores-page',
    ])
  })

  it('finds a page and the first page', () => {
    expect(catalog.find('second')?.title).toBe('Second')
    expect(catalog.find('missing')).toBeUndefined()
    expect(catalog.find(undefined)).toBeUndefined()
    expect(catalog.first()?.slug).toBe('first')
  })

  it('knows the neighbours of a page, across sections', () => {
    const edge = catalog.neighbours('first')
    expect(edge.previous).toBeUndefined()
    expect(edge.next?.slug).toBe('second')
    const crossing = catalog.neighbours('second')
    expect(crossing.previous?.slug).toBe('first')
    expect(crossing.next?.slug).toBe('guide')
    expect(catalog.neighbours('stores-page').next).toBeUndefined()
  })

  it('has no neighbours for an unknown page', () => {
    expect(catalog.neighbours('missing')).toEqual({ previous: undefined, next: undefined })
  })

  it('builds the outline from headings of depth two and three', () => {
    expect(catalog.find('first')?.outline).toEqual([
      { id: 'part-one', text: 'Part one', depth: 2 },
      { id: 'detail', text: 'Detail', depth: 3 },
    ])
  })

  it('leaves out sections that have no pages', () => {
    expect(new Catalog([source({ slug: 'a', title: 'A', section: 'stores', order: 0 })]).sections()).toHaveLength(1)
  })

  it('rejects an unknown section and names the file', () => {
    expect(() => new Catalog([source({ slug: 'a', title: 'A', section: 'guides', order: 0 })])).toThrow(/a\.md: invalid front matter/)
  })

  it('rejects a document in a sub-folder', () => {
    const nested: DocSource = { ...source({ slug: 'a', title: 'A', section: 'stores', order: 0 }), path: '../../../docs/x/a.md' }
    expect(() => new Catalog([nested])).toThrow(/directly in docs/)
  })

  it('rejects a document without front matter', () => {
    const bare: DocSource = { path: '../../../docs/bare.md', content: '# Bare\n' }
    expect(() => new Catalog([bare])).toThrow(/front-matter/)
  })

  it('rejects two documents with the same slug', () => {
    const twin = { ...source({ slug: 'first', title: 'Twin', section: 'stores', order: 5 }), path: '../x/docs/first.md' }
    expect(() => new Catalog([...SOURCES, twin])).toThrow(/same slug/)
  })
})
