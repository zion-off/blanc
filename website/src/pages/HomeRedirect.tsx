import { Navigate } from 'react-router'
import { catalog } from '@/docs/index.ts'
import { pagePath, ROUTE_PATTERNS } from '@/routes.ts'

export function HomeRedirect() {
  const first = catalog.first()
  return <Navigate to={first === undefined ? ROUTE_PATTERNS.notFound : pagePath(first)} replace />
}
