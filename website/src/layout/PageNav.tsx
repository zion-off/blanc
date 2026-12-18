import { ArrowLeft, ArrowRight } from 'lucide-react'
import { Link } from 'react-router'
import type { Neighbours } from '@/docs/types.ts'
import { pagePath } from '@/routes.ts'

const CARD =
  'group flex flex-col gap-1 rounded-surface bg-muted/60 p-5 transition-colors hover:bg-muted'

export function PageNav({ previous, next }: Neighbours) {
  return (
    <nav aria-label="Pages" className="mt-16 grid gap-4 sm:grid-cols-2">
      {previous === undefined ? (
        <span />
      ) : (
        <Link to={pagePath(previous)} className={CARD}>
          <span className="flex items-center gap-1 text-xs text-muted-foreground">
            <ArrowLeft className="size-3" /> Previous
          </span>
          <span className="font-medium">{previous.title}</span>
        </Link>
      )}
      {next === undefined ? null : (
        <Link to={pagePath(next)} className={`${CARD} sm:items-end sm:text-right`}>
          <span className="flex items-center gap-1 text-xs text-muted-foreground">
            Next <ArrowRight className="size-3" />
          </span>
          <span className="font-medium">{next.title}</span>
        </Link>
      )}
    </nav>
  )
}
