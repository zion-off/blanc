import type { ComponentProps } from 'react'
import { Separator } from '@/components/ui/separator.tsx'

type ChildrenProps = Pick<ComponentProps<'p'>, 'children'>

export const Paragraph = ({ children }: ChildrenProps) => (
  <p className="my-4 leading-7 text-pretty">{children}</p>
)

export const UnorderedList = ({ children }: ChildrenProps) => (
  <ul className="my-4 list-disc space-y-2 pl-6 marker:text-muted-foreground">{children}</ul>
)

export const OrderedList = ({ children }: ChildrenProps) => (
  <ol className="my-4 list-decimal space-y-2 pl-6 marker:text-muted-foreground">{children}</ol>
)

export const ListItem = ({ children }: ChildrenProps) => <li className="leading-7">{children}</li>

export const Strong = ({ children }: ChildrenProps) => (
  <strong className="font-semibold">{children}</strong>
)

export const InlineCode = ({ children }: ChildrenProps) => (
  <code className="rounded-inline bg-muted px-1 py-0.5 font-mono text-[0.85em]">{children}</code>
)

export const Quote = ({ children }: ChildrenProps) => (
  <blockquote className="my-6 rounded-surface bg-muted/60 px-5 py-1 text-muted-foreground">
    {children}
  </blockquote>
)

export const Rule = () => <Separator className="my-10" />
