import { Monitor, Moon, Sun, type LucideIcon } from 'lucide-react'
import { Button } from '@/components/ui/button.tsx'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu.tsx'
import { useTheme } from './useTheme.ts'
import { THEME_ORDER, type ThemePreference } from './types.ts'

interface ThemeOption {
  readonly label: string
  readonly icon: LucideIcon
}

const OPTIONS: Readonly<Record<ThemePreference, ThemeOption>> = {
  light: { label: 'Light', icon: Sun },
  dark: { label: 'Dark', icon: Moon },
  system: { label: 'System', icon: Monitor },
}

export function ThemeToggle() {
  const { preference, resolved, select } = useTheme()
  const CurrentIcon = OPTIONS[resolved].icon
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="icon" aria-label="Change theme" />}
      >
        <CurrentIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {THEME_ORDER.map((option) => {
          const { icon: Icon, label } = OPTIONS[option]
          return (
            <DropdownMenuItem
              key={option}
              aria-current={option === preference}
              onClick={() => select(option)}
            >
              <Icon />
              {label}
            </DropdownMenuItem>
          )
        })}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
