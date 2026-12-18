export type LinkKind = 'internal' | 'anchor' | 'external'

const INTERNAL_PREFIX = '/'
const ANCHOR_PREFIX = '#'

export function classifyHref(href: string): LinkKind {
  if (href.startsWith(ANCHOR_PREFIX)) {
    return 'anchor'
  }
  if (href.startsWith(INTERNAL_PREFIX) && !href.startsWith('//')) {
    return 'internal'
  }
  return 'external'
}
