import { useEffect, useState } from 'react'
import type { PageHits, SearchEngine } from './types.ts'

export type SearchState =
  | { readonly status: 'idle' }
  | { readonly status: 'searching'; readonly pages: readonly PageHits[] }
  | { readonly status: 'done'; readonly pages: readonly PageHits[] }
  | { readonly status: 'failed' }

interface Settled {
  readonly term: string
  readonly pages: readonly PageHits[]
  readonly failed: boolean
}

const NOTHING_SETTLED: Settled = { term: '', pages: [], failed: false }

function toState(term: string, settled: Settled): SearchState {
  if (term === '') {
    return { status: 'idle' }
  }
  if (settled.term !== term) {
    return { status: 'searching', pages: settled.pages }
  }
  return settled.failed ? { status: 'failed' } : { status: 'done', pages: settled.pages }
}

export function useSearch(engine: SearchEngine, query: string): SearchState {
  const [settled, setSettled] = useState(NOTHING_SETTLED)
  const term = query.trim()
  if (term === '' && settled !== NOTHING_SETTLED) {
    setSettled(NOTHING_SETTLED)
  }

  useEffect(() => {
    if (term === '') {
      return
    }
    let current = true
    engine.search(term).then(
      (pages) => {
        if (current && pages !== null) {
          setSettled({ term, pages, failed: false })
        }
      },
      (error: unknown) => {
        reportError(new Error(`search: query ${JSON.stringify(term)} failed`, { cause: error }))
        if (current) {
          setSettled({ term, pages: [], failed: true })
        }
      },
    )
    return () => {
      current = false
    }
  }, [engine, term])

  return toState(term, settled)
}
