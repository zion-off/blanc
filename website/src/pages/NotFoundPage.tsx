import { Link } from 'react-router'
import { Button } from '@/components/ui/button.tsx'
import { useDocumentTitle } from '@/hooks/useDocumentTitle.ts'
import { HOME_PATH } from '@/routes.ts'

export function NotFoundPage() {
  useDocumentTitle('Page not found')
  return (
    <main className="mx-auto flex max-w-xl flex-col items-center gap-4 px-6 py-32 text-center">
      <h1 className="text-4xl font-semibold tracking-tight">Page not found</h1>
      <p className="text-muted-foreground">That page does not exist, or it has moved.</p>
      <Button render={<Link to={HOME_PATH} />}>Back to the docs</Button>
    </main>
  )
}
