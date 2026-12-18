import type { DocSource } from './types.ts'

const MODULES = import.meta.glob<string>('../../../docs/*.md', {
  query: '?raw',
  import: 'default',
  eager: true,
})

export function loadSources(): DocSource[] {
  return Object.entries(MODULES).map(([path, content]) => ({ path, content }))
}
