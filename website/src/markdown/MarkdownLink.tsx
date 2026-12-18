import type { ComponentProps } from 'react'
import { Link } from 'react-router'
import { classifyHref } from './href.ts'

type LinkProps = Pick<ComponentProps<'a'>, 'href' | 'children'>

const LINK_CLASS =
  'font-medium text-primary underline-offset-4 hover:underline focus-visible:underline'

export function MarkdownLink({ href, children }: LinkProps) {
  if (href === undefined) {
    return <span>{children}</span>
  }
  switch (classifyHref(href)) {
    case 'internal':
      return (
        <Link to={href} className={LINK_CLASS}>
          {children}
        </Link>
      )
    case 'anchor':
      return (
        <a href={href} className={LINK_CLASS}>
          {children}
        </a>
      )
    case 'external':
      return (
        <a href={href} className={LINK_CLASS} target="_blank" rel="noreferrer noopener">
          {children}
        </a>
      )
  }
}
