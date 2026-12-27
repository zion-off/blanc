import * as pagefind from 'pagefind'
import type { IndexFile } from 'pagefind'
import type { SearchDocument } from './renderDocument.ts'

const EXCLUDED_SELECTORS = ['.language-mermaid']
const PREBUILT_UI_FILE = /-(ui|highlight)\.(js|css)$/

function assertNoErrors(step: string, errors: readonly string[]): void {
  if (errors.length > 0) {
    throw new Error(`search: ${step} failed: ${errors.join('; ')}`)
  }
}

export async function buildIndex(documents: readonly SearchDocument[]): Promise<IndexFile[]> {
  try {
    const { index, errors } = await pagefind.createIndex({
      excludeSelectors: EXCLUDED_SELECTORS,
    })
    assertNoErrors('creating the index', errors)
    if (index === undefined) {
      throw new Error('search: Pagefind returned no index')
    }
    for (const document of documents) {
      const added = await index.addHTMLFile(document)
      assertNoErrors(`indexing ${document.url}`, added.errors)
    }
    const bundle = await index.getFiles()
    assertNoErrors('writing the index', bundle.errors)
    return bundle.files.filter((file) => !PREBUILT_UI_FILE.test(file.path))
  } finally {
    await pagefind.close()
  }
}
