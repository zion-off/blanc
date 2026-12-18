import { visit } from 'unist-util-visit'
import { describe, expect, it } from 'vitest'
import { classifyHref } from '../markdown/href.ts'
import { catalog } from './index.ts'
import { markdownParser } from './markdownParser.ts'
import type { DocPage } from './types.ts'

function linksOf(page: DocPage): string[] {
  const urls: string[] = []
  visit(markdownParser.parse(page.body), 'link', (link) => {
    urls.push(link.url)
  })
  return urls
}

function resolve(page: DocPage, url: string): { target: DocPage | undefined; hash: string } {
  const [path = '', hash = ''] = url.split('#')
  return { target: path === '' ? page : catalog.find(path.slice(1)), hash }
}

describe('links between pages', () => {
  for (const page of catalog.pages()) {
    it(`${page.slug}: every internal link and anchor resolves`, () => {
      for (const url of linksOf(page)) {
        if (classifyHref(url) === 'external') {
          continue
        }
        const { target, hash } = resolve(page, url)
        expect(target, `${url} does not point to a page`).toBeDefined()
        if (hash !== '') {
          const ids = target?.outline.map((entry) => entry.id) ?? []
          expect(ids, `${url} does not point to a heading`).toContain(hash)
        }
      }
    })
  }
})
