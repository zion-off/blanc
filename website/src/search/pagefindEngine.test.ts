import { describe, expect, it, vi } from 'vitest'
import { PagefindEngine, type PagefindModule } from './pagefindEngine.ts'

const MATCHES = { a: 1, b: 3, c: 2, d: 5 }

const SECTIONS = Object.entries(MATCHES).map(([name, count]) => ({
  url: `/hooks#${name}`,
  title: name,
  excerpt: `<mark>${name}</mark>`,
  locations: Array.from({ length: count }, (_, index) => index),
}))

function fakeModule(sections = SECTIONS): PagefindModule {
  const data = {
    url: '/hooks',
    excerpt: 'whole page',
    meta: { title: 'Hooks' },
    sub_results: sections,
  }
  return {
    options: vi.fn(async () => {}),
    init: vi.fn(async () => {}),
    filters: vi.fn(async () => ({})),
    destroy: vi.fn(async () => {}),
    debouncedSearch: async () => ({ results: [{ data: async () => data }] }),
  }
}

describe('PagefindEngine', () => {
  it('groups the most matched sections of a page in reading order', async () => {
    const engine = new PagefindEngine(async () => fakeModule())

    const pages = await engine.search('hook')

    expect(pages).toEqual([
      {
        path: '/hooks',
        title: 'Hooks',
        items: [
          { path: '/hooks#b', title: 'b', excerptHtml: '<mark>b</mark>' },
          { path: '/hooks#c', title: 'c', excerptHtml: '<mark>c</mark>' },
          { path: '/hooks#d', title: 'd', excerptHtml: '<mark>d</mark>' },
        ],
      },
    ])
  })

  it('offers the page itself when only its title matched', async () => {
    const engine = new PagefindEngine(async () => fakeModule([]))

    const pages = await engine.search('hook')

    expect(pages?.[0]?.items).toEqual([
      { path: '/hooks', title: 'Hooks', excerptHtml: 'whole page' },
    ])
  })

  it('discards an index that failed to load and loads it again', async () => {
    const module = fakeModule()
    vi.mocked(module.filters).mockRejectedValueOnce(new Error('no index'))
    const engine = new PagefindEngine(async () => module)

    await expect(engine.prepare()).rejects.toThrow('no index')
    await expect(engine.prepare()).resolves.toBeUndefined()
    expect(module.destroy).toHaveBeenCalledOnce()
  })

  it('keeps result paths relative to the router', async () => {
    const module = fakeModule()
    const engine = new PagefindEngine(async () => module)

    await engine.prepare()
    await engine.search('hook')

    expect(module.options).toHaveBeenCalledExactlyOnceWith({ baseUrl: '/' })
  })

  it('loads again after a failed load', async () => {
    const load = vi
      .fn<() => Promise<PagefindModule>>()
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValue(fakeModule())
    const engine = new PagefindEngine(load)

    await expect(engine.prepare()).rejects.toThrow('offline')
    await expect(engine.prepare()).resolves.toBeUndefined()
  })
})
