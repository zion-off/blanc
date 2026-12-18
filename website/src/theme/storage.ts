import { parseThemePreference, type ThemePreference } from './types.ts'

export interface ThemeStorage {
  read(): ThemePreference
  write(preference: ThemePreference): void
}

const STORAGE_KEY = 'blanc-docs-theme'

export class BrowserThemeStorage implements ThemeStorage {
  private readonly store: Storage

  constructor(store: Storage) {
    this.store = store
  }

  read(): ThemePreference {
    return parseThemePreference(this.store.getItem(STORAGE_KEY))
  }

  write(preference: ThemePreference): void {
    this.store.setItem(STORAGE_KEY, preference)
  }
}
