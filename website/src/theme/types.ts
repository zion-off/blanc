export type ThemePreference = 'light' | 'dark' | 'system'

export type ResolvedTheme = 'light' | 'dark'

export const THEME_ORDER: readonly ThemePreference[] = ['light', 'dark', 'system']

export const DEFAULT_PREFERENCE: ThemePreference = 'system'

export function parseThemePreference(value: string | null): ThemePreference {
  switch (value) {
    case 'light':
    case 'dark':
    case 'system':
      return value
    default:
      return DEFAULT_PREFERENCE
  }
}
