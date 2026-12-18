import { parse } from 'yaml'
import { z } from 'zod'
import { sectionIdSchema } from './sections.ts'
import { markdownParser } from './markdownParser.ts'
import type { FrontMatter } from './types.ts'

const schema = z.object({
  title: z.string().min(1),
  summary: z.string().min(1),
  section: sectionIdSchema,
  order: z.number().int().nonnegative(),
})

export function readFrontMatter(path: string, markdown: string): FrontMatter {
  const first = markdownParser.parse(markdown).children[0]
  if (first?.type !== 'yaml') {
    throw new Error(`${path}: the file must start with a front-matter block`)
  }
  const result = schema.safeParse(parse(first.value))
  if (!result.success) {
    throw new Error(`${path}: invalid front matter: ${z.prettifyError(result.error)}`)
  }
  return result.data
}
