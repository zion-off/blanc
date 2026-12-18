import { BrowserRouter, Route, Routes } from 'react-router'
import { AppShell } from './layout/AppShell.tsx'
import { DocPage } from './pages/DocPage.tsx'
import { HomeRedirect } from './pages/HomeRedirect.tsx'
import { NotFoundPage } from './pages/NotFoundPage.tsx'
import { HOME_PATH, ROUTE_PATTERNS } from './routes.ts'
import type { ThemeStorage } from './theme/storage.ts'
import { ThemeProvider } from './theme/ThemeProvider.tsx'

interface AppProps {
  readonly themeStorage: ThemeStorage
}

export function App({ themeStorage }: AppProps) {
  return (
    <ThemeProvider storage={themeStorage}>
      <BrowserRouter basename={import.meta.env.BASE_URL}>
        <Routes>
          <Route element={<AppShell />}>
            <Route path={HOME_PATH} element={<HomeRedirect />} />
            <Route path={ROUTE_PATTERNS.page} element={<DocPage />} />
            <Route path={ROUTE_PATTERNS.notFound} element={<NotFoundPage />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </ThemeProvider>
  )
}
