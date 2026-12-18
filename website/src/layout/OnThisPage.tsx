import { useMemo } from 'react'
import { SUBSECTION_DEPTH, type OutlineEntry } from '@/docs/types.ts'
import { useActiveHeading } from '@/hooks/useActiveHeading.ts'
import { navItemClass } from './navItem.ts'

interface OnThisPageProps {
  readonly outline: readonly OutlineEntry[]
}

export function OnThisPage({ outline }: OnThisPageProps) {
  const ids = useMemo(() => outline.map((entry) => entry.id), [outline])
  const active = useActiveHeading(ids)
  if (outline.length === 0) {
    return null
  }
  return (
    <nav aria-label="On this page" className="text-sm">
      <p className="mb-3 text-xs font-medium tracking-wide text-muted-foreground uppercase">
        On this page
      </p>
      <ul className="space-y-1">
        {outline.map((entry) => (
          <li key={entry.id} className={entry.depth === SUBSECTION_DEPTH ? 'pl-3' : ''}>
            <a
              href={`#${entry.id}`}
              className={navItemClass(entry.id === active)}
            >
              {entry.text}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  )
}
