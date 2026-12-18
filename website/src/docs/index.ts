import { Catalog } from './catalog.ts'
import { loadSources } from './sources.ts'

export const catalog = new Catalog(loadSources())
