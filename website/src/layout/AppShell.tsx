import { Outlet } from 'react-router'
import { ScrollManager } from './ScrollManager.tsx'
import { SiteHeader } from './SiteHeader.tsx'

export function AppShell() {
  return (
    <div className="min-h-svh bg-background text-foreground">
      <ScrollManager />
      <SiteHeader />
      <Outlet />
    </div>
  )
}
