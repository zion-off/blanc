import type { Element, ElementContent } from 'hast'
import { toHtml } from 'hast-util-to-html'
import rehypeSlug from 'rehype-slug'
import remarkParse from 'remark-parse'
import remarkRehype from 'remark-rehype'
import { unified } from 'unified'
import { readFrontMatter } from '../../src/docs/frontMatter.ts'
import { slugOf } from '../../src/docs/slug.ts'
import type { DocSource } from '../../src/docs/types.ts'
import { REMARK_PLUGINS } from '../../src/markdown/remarkPlugins.ts'
import { pagePath } from '../../src/routes.ts'

export interface SearchDocument {
  readonly url: string
  readonly content: string
}

const processor = unified()
  .use(remarkParse)
  .use(REMARK_PLUGINS)
  .use(remarkRehype)
  .use(rehypeSlug)

function element(
  tagName: string,
  properties: Element['properties'],
  children: ElementContent[] = [],
): Element {
  return { type: 'element', tagName, properties, children }
}

function withoutTitleAnchor(node: ElementContent): ElementContent {
  if (node.type !== 'element' || node.tagName !== 'h1') {
    return node
  }
  const { id: _id, ...properties } = node.properties
  return { ...node, properties }
}

export function renderDocument(source: DocSource): SearchDocument {
  const { title } = readFrontMatter(source.path, source.content)
  const tree = processor.runSync(processor.parse(source.content))
  const body = tree.children.filter((node) => node.type !== 'doctype').map(withoutTitleAnchor)
  const document = element('html', { lang: 'en' }, [
    element('head', {}, [
      element('meta', { dataPagefindMeta: 'title[content]', content: title }),
    ]),
    element('body', {}, body),
  ])
  return { url: pagePath({ slug: slugOf(source.path) }), content: toHtml(document) }
}
