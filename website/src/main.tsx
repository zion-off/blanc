import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import { App } from './App.tsx'
import { applyStoredTheme } from './theme/initial.ts'
import { BrowserThemeStorage } from './theme/storage.ts'

const root = document.getElementById('root')
if (root === null) {
  throw new Error('root element is missing from index.html')
}

const themeStorage = new BrowserThemeStorage(window.localStorage)
applyStoredTheme(themeStorage, document.documentElement)

createRoot(root).render(
  <StrictMode>
    <App themeStorage={themeStorage} />
  </StrictMode>,
)
