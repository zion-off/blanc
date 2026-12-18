import { NavLink } from 'react-router'
import { catalog } from '@/docs/index.ts'
import { SECTIONS } from '@/docs/sections.ts'
import { pagePath } from '@/routes.ts'
import { navItemClass } from './navItem.ts'

interface DocNavProps {
  readonly onNavigate?: () => void
}

export function DocNav({ onNavigate }: DocNavProps) {
  return (
    <nav aria-label="Documentation" className="flex flex-col gap-6">
      {catalog.sections().map(({ section, pages }) => (
        <div key={section}>
          <p className="mb-1.5 px-3 text-xs font-medium tracking-wide text-muted-foreground uppercase">
            {SECTIONS[section].title}
          </p>
          <div className="flex flex-col gap-0.5">
            {pages.map((page) => (
              <NavLink
                key={page.slug}
                to={pagePath(page)}
                onClick={onNavigate}
                className={({ isActive }) => navItemClass(isActive)}
              >
                {page.title}
              </NavLink>
            ))}
          </div>
        </div>
      ))}
    </nav>
  )
}
