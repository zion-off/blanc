import type { MermaidConfig } from 'mermaid'

type ThemeVariables = NonNullable<MermaidConfig['themeVariables']>

type ThemeToken = 'background' | 'foreground' | 'muted' | 'mutedForeground' | 'primary' | 'border'

const CSS_VARIABLES: Readonly<Record<ThemeToken, string>> = {
  background: '--background',
  foreground: '--foreground',
  muted: '--muted',
  mutedForeground: '--muted-foreground',
  primary: '--primary',
  border: '--border',
}

function token(name: ThemeToken): string {
  return getComputedStyle(document.documentElement).getPropertyValue(CSS_VARIABLES[name]).trim()
}

export function diagramThemeVariables(): ThemeVariables {
  const text = token('foreground')
  const fill = token('muted')
  const line = token('mutedForeground')
  return {
    fontFamily: getComputedStyle(document.documentElement).fontFamily,
    background: token('background'),
    primaryColor: fill,
    primaryTextColor: text,
    primaryBorderColor: line,
    secondaryColor: fill,
    tertiaryColor: fill,
    lineColor: line,
    textColor: text,
    noteBkgColor: token('background'),
    noteTextColor: text,
    noteBorderColor: line,
    actorBkg: fill,
    actorBorder: line,
    actorTextColor: text,
    actorLineColor: line,
    signalColor: line,
    signalTextColor: text,
    labelBoxBkgColor: fill,
    labelBoxBorderColor: line,
    labelTextColor: text,
    edgeLabelBackground: token('background'),
    arrowheadColor: line,
  }
}
