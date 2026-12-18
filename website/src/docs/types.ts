import type { SectionId } from './sections.ts'

export const SECTION_DEPTH = 2
export const SUBSECTION_DEPTH = 3

export type OutlineDepth = typeof SECTION_DEPTH | typeof SUBSECTION_DEPTH

export interface OutlineEntry {
  readonly id: string
  readonly text: string
  readonly depth: OutlineDepth
}

export interface FrontMatter {
  readonly title: string
  readonly summary: string
  readonly section: SectionId
  readonly order: number
}

export interface DocSource {
  readonly path: string
  readonly content: string
}

export interface DocPage extends FrontMatter {
  readonly slug: string
  readonly body: string
  readonly outline: readonly OutlineEntry[]
}

export interface SectionPages {
  readonly section: SectionId
  readonly pages: readonly DocPage[]
}

export interface Neighbours {
  readonly previous: DocPage | undefined
  readonly next: DocPage | undefined
}
