import { useCallback, useEffect, useLayoutEffect, useMemo, useState, type ReactNode } from 'react'
import { ThemeContext, type ThemeState } from './context.ts'
import { applyTheme, resolveTheme, watchSystemTheme } from './resolve.ts'
import type { ThemeStorage } from './storage.ts'
import type { ThemePreference } from './types.ts'

interface ThemeProviderProps {
  readonly storage: ThemeStorage
  readonly children: ReactNode
}

export function ThemeProvider({ storage, children }: ThemeProviderProps) {
  const [preference, setPreference] = useState<ThemePreference>(() => storage.read())
  const [resolved, setResolved] = useState(() => resolveTheme(preference))

  useEffect(() => {
    const refresh = () => setResolved(resolveTheme(preference))
    refresh()
    return watchSystemTheme(refresh)
  }, [preference])

  useLayoutEffect(() => {
    applyTheme(document.documentElement, resolved)
  }, [resolved])

  const select = useCallback(
    (next: ThemePreference) => {
      storage.write(next)
      setPreference(next)
    },
    [storage],
  )

  const state = useMemo<ThemeState>(
    () => ({ preference, resolved, select }),
    [preference, resolved, select],
  )

  return <ThemeContext.Provider value={state}>{children}</ThemeContext.Provider>
}
