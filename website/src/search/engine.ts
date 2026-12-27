import { BUNDLE_DIRECTORY } from './bundleDirectory.ts'
import { PagefindEngine, type PagefindModule } from './pagefindEngine.ts'

const SCRIPT_URL = `${import.meta.env.BASE_URL}${BUNDLE_DIRECTORY}/pagefind.js`

function loadPagefind(): Promise<PagefindModule> {
  return import(/* @vite-ignore */ SCRIPT_URL)
}

export const searchEngine = new PagefindEngine(loadPagefind)
