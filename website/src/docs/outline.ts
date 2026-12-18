import GithubSlugger from 'github-slugger'
import { toString } from 'mdast-util-to-string'
import { visit } from 'unist-util-visit'
import { markdownParser } from './markdownParser.ts'
import {
  SECTION_DEPTH,
  SUBSECTION_DEPTH,
  type OutlineDepth,
  type OutlineEntry,
} from './types.ts'

function toOutlineDepth(depth: number): OutlineDepth | undefined {
  switch (depth) {
    case SECTION_DEPTH:
      return SECTION_DEPTH
    case SUBSECTION_DEPTH:
      return SUBSECTION_DEPTH
    default:
      return undefined
  }
}

export function extractOutline(markdown: string): OutlineEntry[] {
  const slugger = new GithubSlugger()
  const entries: OutlineEntry[] = []
  visit(markdownParser.parse(markdown), 'heading', (heading) => {
    const text = toString(heading)
    const id = slugger.slug(text)
    const depth = toOutlineDepth(heading.depth)
    if (depth !== undefined) {
      entries.push({ id, text, depth })
    }
  })
  return entries
}
