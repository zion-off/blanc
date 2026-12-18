import { useContext } from 'react'
import { ThemeContext, type ThemeState } from './context.ts'

export function useTheme(): ThemeState {
  const state = useContext(ThemeContext)
  if (state === undefined) {
    throw new Error('useTheme must be used inside ThemeProvider')
  }
  return state
}
