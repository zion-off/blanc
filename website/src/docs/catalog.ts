import { readFrontMatter } from './frontMatter.ts'
import { extractOutline } from './outline.ts'
import { SECTION_ORDER } from './sections.ts'
import { slugOf } from './slug.ts'
import type { DocPage, DocSource, Neighbours, SectionPages } from './types.ts'

function buildPage(source: DocSource): DocPage {
  return {
    slug: slugOf(source.path),
    ...readFrontMatter(source.path, source.content),
    body: source.content,
    outline: extractOutline(source.content),
  }
}

function byOrder(a: DocPage, b: DocPage): number {
  return a.order - b.order || a.title.localeCompare(b.title)
}

export class Catalog {
  private readonly sectionPages: readonly SectionPages[]
  private readonly ordered: readonly DocPage[]

  constructor(sources: readonly DocSource[]) {
    const pages = sources.map(buildPage)
    this.assertUniqueSlugs(pages)
    this.sectionPages = SECTION_ORDER.map((section) => ({
      section,
      pages: pages.filter((page) => page.section === section).sort(byOrder),
    })).filter((group) => group.pages.length > 0)
    this.ordered = this.sectionPages.flatMap((group) => group.pages)
  }

  sections(): readonly SectionPages[] {
    return this.sectionPages
  }

  pages(): readonly DocPage[] {
    return this.ordered
  }

  first(): DocPage | undefined {
    return this.ordered[0]
  }

  find(slug: string | undefined): DocPage | undefined {
    return this.ordered.find((page) => page.slug === slug)
  }

  neighbours(slug: string): Neighbours {
    const index = this.ordered.findIndex((page) => page.slug === slug)
    if (index < 0) {
      return { previous: undefined, next: undefined }
    }
    return { previous: this.ordered[index - 1], next: this.ordered[index + 1] }
  }

  private assertUniqueSlugs(pages: readonly DocPage[]): void {
    if (new Set(pages.map((page) => page.slug)).size !== pages.length) {
      throw new Error('two documents have the same slug')
    }
  }
}
