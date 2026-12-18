const DOCUMENT_PATH = /docs\/([^/]+)\.md$/

export function slugOf(path: string): string {
  const slug = DOCUMENT_PATH.exec(path)?.[1]
  if (slug === undefined) {
    throw new Error(`${path}: documents must live directly in docs/ and end in .md`)
  }
  return slug
}
