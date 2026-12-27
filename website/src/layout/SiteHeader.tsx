import { Link } from 'react-router'
import { HOME_PATH } from '@/routes.ts'
import { SiteSearch } from '@/search/SiteSearch.tsx'
import { ThemeToggle } from '@/theme/ThemeToggle.tsx'
import { MobileNav } from './MobileNav.tsx'

export function SiteHeader() {
  return (
    <header className="sticky top-0 z-40 border-b bg-background/72 backdrop-blur-xl backdrop-saturate-150">
      <div className="mx-auto grid h-14 max-w-[88rem] grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-2 px-4 sm:px-6">
        <MobileNav />
        <Link to={HOME_PATH} className="col-start-2 text-lg font-semibold tracking-tight">
          blanc
        </Link>
        <div className="col-start-3 flex items-center gap-2 justify-self-end">
          <SiteSearch />
          <ThemeToggle />
        </div>
      </div>
    </header>
  )
}
