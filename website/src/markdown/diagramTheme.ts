import type { MermaidConfig } from 'mermaid'

type ThemeVariables = NonNullable<MermaidConfig['themeVariables']>

type ThemeToken =
  | 'background'
  | 'foreground'
  | 'accent'
  | 'mutedForeground'
  | 'primary'
  | 'border'

const CSS_VARIABLES: Readonly<Record<ThemeToken, string>> = {
  background: '--background',
  foreground: '--foreground',
  accent: '--accent',
  mutedForeground: '--muted-foreground',
  primary: '--primary',
  border: '--border',
}

function token(name: ThemeToken): string {
  return getComputedStyle(document.documentElement).getPropertyValue(CSS_VARIABLES[name]).trim()
}

export function diagramThemeVariables(): ThemeVariables {
  const text = token('foreground')
  const fill = token('accent')
  const line = token('mutedForeground')
  const edge = token('border')
  return {
    fontFamily: getComputedStyle(document.documentElement).fontFamily,
    background: token('background'),
    primaryColor: fill,
    primaryTextColor: text,
    primaryBorderColor: edge,
    secondaryColor: fill,
    tertiaryColor: fill,
    lineColor: line,
    textColor: text,
    noteBkgColor: token('background'),
    noteTextColor: text,
    noteBorderColor: edge,
    actorBkg: fill,
    actorBorder: edge,
    actorTextColor: text,
    actorLineColor: line,
    signalColor: line,
    signalTextColor: text,
    labelBoxBkgColor: fill,
    labelBoxBorderColor: edge,
    labelTextColor: text,
    edgeLabelBackground: token('background'),
    arrowheadColor: line,
  }
}

const ROLES = ['front', 'core', 'adapter'] as const

function cssVariable(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim()
}

// Mermaid rejects var() in classDef, so the role colors are resolved here
// and appended to flowchart sources. Docs only say which role a node has,
// for example `class CLI,TUI front`.
export function diagramRoleStyles(): string {
  return ROLES.map(
    (role) =>
      `classDef ${role} fill:${cssVariable(`--diagram-${role}-fill`)},stroke:${cssVariable(`--diagram-${role}-line`)}`,
  ).join('\n')
}
