import { useEffect } from 'react'

const SITE_NAME = 'blanc'

export function useDocumentTitle(title: string | undefined): void {
  useEffect(() => {
    document.title = title === undefined ? SITE_NAME : `${title} · ${SITE_NAME}`
  }, [title])
}
