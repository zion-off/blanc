import type { MermaidConfig } from 'mermaid'
import { diagramRoleStyles, diagramThemeVariables } from './diagramTheme.ts'

const FLOWCHART = /^\s*(flowchart|graph)\b/

const UNSAFE_ID_CHARACTERS = /[^a-zA-Z0-9_-]/g

const FONT_SIZE = 13
const ACTOR_WIDTH = 120
const ACTOR_MARGIN = 24

function diagramConfig(): MermaidConfig {
  return {
    startOnLoad: false,
    securityLevel: 'strict',
    theme: 'base',
    themeVariables: diagramThemeVariables(),
    flowchart: { useMaxWidth: false, padding: 14, curve: 'rounded', nodeSpacing: 40, rankSpacing: 48 },
    sequence: {
      useMaxWidth: false,
      width: ACTOR_WIDTH,
      actorMargin: ACTOR_MARGIN,
      messageFontSize: FONT_SIZE,
      noteFontSize: FONT_SIZE,
      actorFontSize: FONT_SIZE,
    },
  }
}

export async function renderDiagram(id: string, source: string): Promise<string> {
  const { default: mermaid } = await import('mermaid')
  mermaid.initialize(diagramConfig())
  const { svg } = await mermaid.render(
    id.replace(UNSAFE_ID_CHARACTERS, ''),
    FLOWCHART.test(source) ? `${source}\n${diagramRoleStyles()}` : source,
  )
  return svg
}
