import type { ResolvedTheme, ThemePreference } from './types.ts'

const DARK_QUERY = '(prefers-color-scheme: dark)'
const DARK_CLASS = 'dark'

export function systemTheme(): ResolvedTheme {
  return window.matchMedia(DARK_QUERY).matches ? 'dark' : 'light'
}

export function resolveTheme(preference: ThemePreference): ResolvedTheme {
  return preference === 'system' ? systemTheme() : preference
}

export function applyTheme(root: HTMLElement, theme: ResolvedTheme): void {
  root.classList.toggle(DARK_CLASS, theme === 'dark')
  root.style.colorScheme = theme
}

export function watchSystemTheme(onChange: () => void): () => void {
  const query = window.matchMedia(DARK_QUERY)
  query.addEventListener('change', onChange)
  return () => query.removeEventListener('change', onChange)
}
