import { Link2 } from 'lucide-react'
import type { ComponentProps } from 'react'

export type HeadingTag = 'h1' | 'h2' | 'h3' | 'h4'

type HeadingProps = Pick<ComponentProps<'h1'>, 'id' | 'children'>

const HEADING_CLASS: Readonly<Record<HeadingTag, string>> = {
  h1: 'mb-4 text-4xl font-semibold tracking-tight text-balance sm:text-5xl',
  h2: 'mt-14 mb-4 text-2xl font-semibold tracking-tight scroll-mt-24 sm:text-3xl',
  h3: 'mt-10 mb-3 text-xl font-semibold tracking-tight scroll-mt-24',
  h4: 'mt-8 mb-2 text-base font-semibold scroll-mt-24',
}

export function createHeading(Tag: HeadingTag) {
  return function MarkdownHeading({ id, children }: HeadingProps) {
    if (id === undefined || Tag === 'h1') {
      return <Tag className={HEADING_CLASS[Tag]}>{children}</Tag>
    }
    return (
      <Tag id={id} className={`group ${HEADING_CLASS[Tag]}`}>
        {children}
        <a
          href={`#${id}`}
          aria-label="Link to this section"
          className="ml-2 inline-block align-middle text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100"
        >
          <Link2 className="size-4" />
        </a>
      </Tag>
    )
  }
}
