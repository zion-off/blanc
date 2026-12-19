import { z } from 'zod'

export const sectionIdSchema = z.enum([
  'getting-started',
  'using-blanc',
  'customizing',
  'plugins',
  'stores',
  'developing',
])

export type SectionId = z.infer<typeof sectionIdSchema>

export interface Section {
  readonly id: SectionId
  readonly title: string
}

export const SECTIONS: Readonly<Record<SectionId, Section>> = {
  'getting-started': { id: 'getting-started', title: 'Getting started' },
  'using-blanc': { id: 'using-blanc', title: 'Using blanc' },
  customizing: { id: 'customizing', title: 'Customizing' },
  plugins: { id: 'plugins', title: 'Plugins' },
  stores: { id: 'stores', title: 'Building stores' },
  developing: { id: 'developing', title: 'Developing' },
}

export const SECTION_ORDER: readonly SectionId[] = sectionIdSchema.options
