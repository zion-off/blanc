import type { ComponentProps } from 'react'
import { CodeBlock } from './CodeBlock.tsx'
import { mermaidSource } from './diagram.ts'
import { MermaidDiagram } from './MermaidDiagram.tsx'

type PreProps = Pick<ComponentProps<'pre'>, 'children'>

export function PreBlock({ children }: PreProps) {
  const diagram = mermaidSource(children)
  return diagram === undefined ? <CodeBlock>{children}</CodeBlock> : <MermaidDiagram source={diagram} />
}
