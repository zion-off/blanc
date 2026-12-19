import ReactMarkdown, { type Components } from 'react-markdown'
import remarkFrontmatter from 'remark-frontmatter'
import remarkGfm from 'remark-gfm'
import type { PluggableList } from 'unified'
import rehypeHighlight from 'rehype-highlight'
import rehypeSlug from 'rehype-slug'
import { HIGHLIGHT_OPTIONS } from './highlight.ts'
import { PreBlock } from './PreBlock.tsx'
import {
  InlineCode,
  ListItem,
  OrderedList,
  Paragraph,
  Quote,
  Rule,
  Strong,
  UnorderedList,
} from './elements.tsx'
import { createHeading } from './MarkdownHeading.tsx'
import { MarkdownLink } from './MarkdownLink.tsx'
import {
  MarkdownTable,
  MarkdownTableBody,
  MarkdownTableCell,
  MarkdownTableHead,
  MarkdownTableHeader,
  MarkdownTableRow,
} from './MarkdownTable.tsx'

const COMPONENTS: Components = {
  h1: createHeading('h1'),
  h2: createHeading('h2'),
  h3: createHeading('h3'),
  h4: createHeading('h4'),
  p: Paragraph,
  a: MarkdownLink,
  ul: UnorderedList,
  ol: OrderedList,
  li: ListItem,
  strong: Strong,
  code: InlineCode,
  pre: PreBlock,
  blockquote: Quote,
  hr: Rule,
  table: MarkdownTable,
  thead: MarkdownTableHeader,
  tbody: MarkdownTableBody,
  tr: MarkdownTableRow,
  th: MarkdownTableHead,
  td: MarkdownTableCell,
}

const REMARK_PLUGINS = [remarkGfm, remarkFrontmatter]
const REHYPE_PLUGINS: PluggableList = [rehypeSlug, [rehypeHighlight, HIGHLIGHT_OPTIONS]]

interface MarkdownProps {
  readonly source: string
}

export function Markdown({ source }: MarkdownProps) {
  return (
    <ReactMarkdown
      remarkPlugins={REMARK_PLUGINS}
      rehypePlugins={REHYPE_PLUGINS}
      components={COMPONENTS}
    >
      {source}
    </ReactMarkdown>
  )
}
