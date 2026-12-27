const BASE =
  'block rounded-surface px-3 py-1.5 text-sm transition-colors focus-visible:-outline-offset-2'
const ACTIVE = 'bg-muted font-medium text-foreground'
const IDLE = 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'

export function navItemClass(active: boolean): string {
  return `${BASE} ${active ? ACTIVE : IDLE}`
}
