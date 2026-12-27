import { Autocomplete } from '@base-ui/react/autocomplete'
import { Link } from 'react-router'
import type { PageHits, SearchHit } from './types.ts'

interface SearchResultsProps {
  readonly onSelect: () => void
}

export function SearchResults({ onSelect }: SearchResultsProps) {
  return (
    <Autocomplete.List className="overflow-y-auto overscroll-contain border-t px-2 pb-2 empty:hidden">
      {(page: PageHits) => (
        <Autocomplete.Group key={page.path} items={page.items} className="pt-2">
          <Autocomplete.GroupLabel className="px-3 py-1 text-xs font-medium tracking-wide text-muted-foreground uppercase">
            {page.title}
          </Autocomplete.GroupLabel>
          <Autocomplete.Collection>
            {(hit: SearchHit) => (
              <Autocomplete.Item
                key={hit.path}
                value={hit}
                render={<Link to={hit.path} />}
                onClick={onSelect}
                className="block scroll-my-2 rounded-surface px-3 py-2 data-highlighted:bg-muted"
              >
                <span className="block font-medium">{hit.title}</span>
                <span
                  className="line-clamp-2 text-muted-foreground [&_mark]:bg-transparent [&_mark]:font-semibold [&_mark]:text-primary"
                  dangerouslySetInnerHTML={{ __html: hit.excerptHtml }}
                />
              </Autocomplete.Item>
            )}
          </Autocomplete.Collection>
        </Autocomplete.Group>
      )}
    </Autocomplete.List>
  )
}
