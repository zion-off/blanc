import { isValidElement, type ReactNode } from 'react'

interface CodeProps {
  readonly className?: string
  readonly children?: ReactNode
}

const MERMAID_CLASS = 'language-mermaid'

export function mermaidSource(preChildren: ReactNode): string | undefined {
  if (!isValidElement<CodeProps>(preChildren)) {
    return undefined
  }
  const { className, children } = preChildren.props
  if (className !== MERMAID_CLASS || typeof children !== 'string') {
    return undefined
  }
  return children
}
