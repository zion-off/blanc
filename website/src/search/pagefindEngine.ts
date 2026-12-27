import type { PageHits, SearchEngine } from './types.ts'

export interface PagefindSubResult {
  readonly url: string
  readonly title: string
  readonly excerpt: string
  readonly locations: readonly number[]
}

export interface PagefindResultData {
  readonly url: string
  readonly excerpt: string
  readonly meta: { readonly title?: string }
  readonly sub_results: readonly PagefindSubResult[]
}

export interface PagefindModule {
  options(options: { readonly baseUrl: string }): Promise<void>
  init(): Promise<void>
  filters(): Promise<unknown>
  destroy(): Promise<void>
  debouncedSearch(
    query: string,
  ): Promise<{ readonly results: readonly { data(): Promise<PagefindResultData> }[] } | null>
}

export type PagefindLoader = () => Promise<PagefindModule>

const MAX_PAGES = 6
const MAX_SECTIONS_PER_PAGE = 3

function mostMatched(sections: readonly PagefindSubResult[]): readonly PagefindSubResult[] {
  const best = new Set(
    sections
      .toSorted((a, b) => b.locations.length - a.locations.length)
      .slice(0, MAX_SECTIONS_PER_PAGE),
  )
  return sections.filter((section) => best.has(section))
}

function toPageHits(data: PagefindResultData): PageHits {
  const title = data.meta.title ?? data.url
  const wholePage = { url: data.url, title, excerpt: data.excerpt, locations: [] }
  const sections = data.sub_results.length === 0 ? [wholePage] : mostMatched(data.sub_results)
  return {
    path: data.url,
    title,
    items: sections.map((section) => ({
      path: section.url,
      title: section.title,
      excerptHtml: section.excerpt,
    })),
  }
}

export class PagefindEngine implements SearchEngine {
  private readonly load: PagefindLoader
  private module: Promise<PagefindModule> | undefined

  constructor(load: PagefindLoader) {
    this.load = load
  }

  async prepare(): Promise<void> {
    await this.ready()
  }

  async search(query: string): Promise<readonly PageHits[] | null> {
    const pagefind = await this.ready()
    const response = await pagefind.debouncedSearch(query)
    if (response === null) {
      return null
    }
    const pages = await Promise.all(
      response.results.slice(0, MAX_PAGES).map((result) => result.data()),
    )
    return pages.map(toPageHits)
  }

  private ready(): Promise<PagefindModule> {
    this.module ??= this.initialize().catch((error: unknown) => {
      this.module = undefined
      throw error
    })
    return this.module
  }

  private async initialize(): Promise<PagefindModule> {
    const pagefind = await this.load()
    try {
      await pagefind.options({ baseUrl: '/' })
      await pagefind.init()
      await pagefind.filters()
    } catch (error) {
      await pagefind.destroy()
      throw error
    }
    return pagefind
  }
}
