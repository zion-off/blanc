import { createContext } from 'react'
import type { ResolvedTheme, ThemePreference } from './types.ts'

export interface ThemeState {
  readonly preference: ThemePreference
  readonly resolved: ResolvedTheme
  readonly select: (preference: ThemePreference) => void
}

export const ThemeContext = createContext<ThemeState | undefined>(undefined)
