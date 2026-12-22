import { useEffect, useId, useState } from 'react'
import { useTheme } from '@/theme/useTheme.ts'
import { renderDiagram } from './renderDiagram.ts'

interface MermaidDiagramProps {
  readonly source: string
}

type DiagramState =
  | { readonly status: 'loading' }
  | { readonly status: 'ready'; readonly svg: string }
  | { readonly status: 'failed' }

export function MermaidDiagram({ source }: MermaidDiagramProps) {
  const { resolved } = useTheme()
  const id = useId()
  const [state, setState] = useState<DiagramState>({ status: 'loading' })

  useEffect(() => {
    let current = true
    renderDiagram(id, source).then(
      (svg) => current && setState({ status: 'ready', svg }),
      () => current && setState({ status: 'failed' }),
    )
    return () => {
      current = false
    }
  }, [id, source, resolved])

  if (state.status === 'failed') {
    return <pre className="my-6 overflow-x-auto rounded-surface bg-muted p-5 text-sm">{source}</pre>
  }
  return (
    <figure
      aria-busy={state.status === 'loading'}
      className="mermaid-diagram my-8 flex min-h-24 justify-center overflow-x-auto rounded-xl border border-border bg-card p-8 [&_svg]:h-auto [&_svg]:max-w-full"
      dangerouslySetInnerHTML={state.status === 'ready' ? { __html: state.svg } : undefined}
    />
  )
}
