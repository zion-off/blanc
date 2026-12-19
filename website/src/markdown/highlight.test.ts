import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import rehypeHighlight from 'rehype-highlight'
import remarkParse from 'remark-parse'
import remarkRehype from 'remark-rehype'
import { unified } from 'unified'
import { visit } from 'unist-util-visit'
import { describe, expect, it } from 'vitest'
import { HIGHLIGHT_OPTIONS } from './highlight.ts'
import { Markdown } from './Markdown.tsx'

function render(source: string): string {
  return renderToStaticMarkup(createElement(Markdown, { source }))
}

describe('code highlighting', () => {
  it.each([
    ['go', 'func main() {}', 'hljs-keyword'],
    ['sh', 'echo "hi" # note', 'hljs-string'],
    ['toml', 'plugins = ["claude"]', 'hljs-string'],
    ['json', '{"a": 1}', 'hljs-number'],
  ])('highlights %s', (language, code, tokenClass) => {
    expect(render('```' + language + '\n' + code + '\n```')).toContain(tokenClass)
  })

  it('leaves a fence without a language plain', () => {
    expect(render('```\nfunc main() {}\n```')).not.toContain('hljs')
  })

  it('leaves a text fence plain', () => {
    expect(render('```text\nfunc main() {}\n```')).not.toContain('hljs-keyword')
  })

  it('keeps the mermaid fence recognisable', () => {
    const processor = unified().use(remarkParse).use(remarkRehype).use(rehypeHighlight, HIGHLIGHT_OPTIONS)
    const tree = processor.runSync(processor.parse('```mermaid\nflowchart TD\n  A --> B\n```'))
    const classes: unknown[] = []
    visit(tree, 'element', (element) => {
      if (element.tagName === 'code') {
        classes.push(element.properties['className'])
      }
    })
    expect(classes).toEqual([['language-mermaid']])
  })
})
