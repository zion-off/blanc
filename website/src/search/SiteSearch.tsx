import { Dialog } from '@base-ui/react/dialog'
import { Search } from 'lucide-react'
import { useCallback, useState } from 'react'
import { Button } from '@/components/ui/button.tsx'
import { searchEngine } from './engine.ts'
import { SearchPanel } from './SearchPanel.tsx'
import { useSearchShortcut } from './useSearchShortcut.ts'

const SHORTCUT_LABEL = /Mac|iPhone|iPad/.test(navigator.userAgent) ? '⌘K' : 'Ctrl K'

function prepareSearch(): void {
  searchEngine.prepare().catch((error: unknown) => {
    reportError(new Error('search: loading the index failed', { cause: error }))
  })
}

export function SiteSearch() {
  const [open, setOpen] = useState(false)
  const show = useCallback(() => {
    prepareSearch()
    setOpen(true)
  }, [])
  useSearchShortcut(show)

  return (
    <Dialog.Root open={open} onOpenChange={setOpen}>
      <Button
        variant="outline"
        aria-label="Search the docs"
        aria-keyshortcuts="Control+K Meta+K"
        onClick={show}
        className="max-sm:size-8 max-sm:border-transparent max-sm:bg-transparent max-sm:px-0 sm:text-muted-foreground md:w-56 md:justify-start max-sm:dark:border-transparent max-sm:dark:bg-transparent max-sm:dark:hover:bg-muted/50"
      >
        <Search />
        <span className="hidden sm:inline">Search</span>
        <kbd className="ml-auto hidden font-sans text-xs sm:inline">{SHORTCUT_LABEL}</kbd>
      </Button>
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-50 bg-black/30 supports-backdrop-filter:backdrop-blur-xs" />
        <Dialog.Popup className="fixed top-[10vh] left-1/2 z-50 flex max-h-[75vh] w-[min(40rem,calc(100vw-2rem))] -translate-x-1/2 flex-col overflow-hidden rounded-xl border bg-popover text-sm text-popover-foreground shadow-lg">
          <Dialog.Title className="sr-only">Search</Dialog.Title>
          <SearchPanel engine={searchEngine} onSelect={() => setOpen(false)} />
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
