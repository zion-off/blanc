import { useEffect, useState } from 'react'

const TOP_OFFSET = '-80px 0px -70% 0px'

export function useActiveHeading(ids: readonly string[]): string | undefined {
  const [observed, setObserved] = useState<string | undefined>(undefined)

  useEffect(() => {
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries.find((entry) => entry.isIntersecting)
        if (visible !== undefined) {
          setObserved(visible.target.id)
        }
      },
      { rootMargin: TOP_OFFSET },
    )
    for (const id of ids) {
      const element = document.getElementById(id)
      if (element !== null) {
        observer.observe(element)
      }
    }
    return () => observer.disconnect()
  }, [ids])

  return observed !== undefined && ids.includes(observed) ? observed : ids[0]
}
