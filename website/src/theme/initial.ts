import type { ThemeStorage } from './storage.ts'
import { applyTheme, resolveTheme } from './resolve.ts'

export function applyStoredTheme(storage: ThemeStorage, root: HTMLElement): void {
  applyTheme(root, resolveTheme(storage.read()))
}
