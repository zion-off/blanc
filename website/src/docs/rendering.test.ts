import rehypeSlug from 'rehype-slug'
import remarkFrontmatter from 'remark-frontmatter'
import remarkParse from 'remark-parse'
import remarkRehype from 'remark-rehype'
import { unified } from 'unified'
import { visit } from 'unist-util-visit'
import { describe, expect, it } from 'vitest'
import { catalog } from './index.ts'

const HEADING = /^h[23]$/

const renderer = unified()
  .use(remarkParse)
  .use(remarkFrontmatter, ['yaml'])
  .use(remarkRehype)
  .use(rehypeSlug)

function renderedHeadingIds(markdown: string): string[] {
  const tree = renderer.runSync(renderer.parse(markdown))
  const ids: string[] = []
  visit(tree, 'element', (element) => {
    const id = element.properties['id']
    if (HEADING.test(element.tagName) && typeof id === 'string') {
      ids.push(id)
    }
  })
  return ids
}

describe('outline and rendering', () => {
  for (const page of catalog.pages()) {
    it(`${page.slug}: outline ids match the rendered heading ids`, () => {
      expect(page.outline.map((entry) => entry.id)).toEqual(renderedHeadingIds(page.body))
    })
  }
})
