import { Navigate, useParams } from 'react-router'
import { catalog } from '@/docs/index.ts'
import { useDocumentTitle } from '@/hooks/useDocumentTitle.ts'
import { DocNav } from '@/layout/DocNav.tsx'
import { OnThisPage } from '@/layout/OnThisPage.tsx'
import { PageNav } from '@/layout/PageNav.tsx'
import { Markdown } from '@/markdown/Markdown.tsx'
import { ROUTE_PATTERNS } from '@/routes.ts'

export function DocPage() {
  const { slug } = useParams()
  const page = catalog.find(slug)
  useDocumentTitle(page?.title)

  if (page === undefined) {
    return <Navigate to={ROUTE_PATTERNS.notFound} replace />
  }
  return (
    <div className="mx-auto grid max-w-[88rem] gap-10 px-4 pt-10 pb-24 sm:px-6 lg:grid-cols-[15rem_minmax(0,1fr)] xl:grid-cols-[15rem_minmax(0,1fr)_14rem]">
      <aside className="sticky top-24 hidden h-[calc(100svh-7rem)] overflow-y-auto lg:block">
        <DocNav />
      </aside>
      <main className="min-w-0 max-w-3xl">
        <Markdown source={page.body} />
        <PageNav {...catalog.neighbours(page.slug)} />
      </main>
      <aside className="sticky top-24 hidden h-[calc(100svh-7rem)] overflow-y-auto xl:block">
        <OnThisPage outline={page.outline} />
      </aside>
    </div>
  )
}
