import { Autocomplete } from '@base-ui/react/autocomplete'
import { Search } from 'lucide-react'
import { useState } from 'react'
import { SearchResults } from './SearchResults.tsx'
import type { SearchEngine } from './types.ts'
import { useSearch, type SearchState } from './useSearch.ts'

interface SearchPanelProps {
  readonly engine: SearchEngine
  readonly onSelect: () => void
}

function statusMessage(state: SearchState): string {
  switch (state.status) {
    case 'idle':
      return ''
    case 'searching':
      return state.pages.length === 0 ? 'Searching…' : ''
    case 'done':
      return state.pages.length === 0 ? 'No results.' : ''
    case 'failed':
      return 'Search is unavailable. Reload the page and try again.'
  }
}

export function SearchPanel({ engine, onSelect }: SearchPanelProps) {
  const [query, setQuery] = useState('')
  const state = useSearch(engine, query)
  const message = statusMessage(state)

  return (
    <Autocomplete.Root
      inline
      open
      mode="none"
      autoHighlight="always"
      items={'pages' in state ? state.pages : []}
      value={query}
      onValueChange={(value, details) => {
        if (details.reason !== 'item-press') {
          setQuery(value)
        }
      }}
    >
      <div className="flex shrink-0 items-center gap-3 px-5">
        <Search className="size-4 text-muted-foreground" />
        <Autocomplete.Input
          aria-label="Search the docs"
          placeholder="Search the docs"
          className="h-12 w-full bg-transparent text-base outline-none placeholder:text-muted-foreground"
        />
      </div>
      <Autocomplete.Status>
        {message !== '' && <p className="border-t px-5 py-4 text-muted-foreground">{message}</p>}
      </Autocomplete.Status>
      <SearchResults onSelect={onSelect} />
    </Autocomplete.Root>
  )
}
