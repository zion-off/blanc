import { useEffect } from 'react'
import { useLocation } from 'react-router'

export function ScrollManager() {
  const { pathname, hash, key } = useLocation()
  useEffect(() => {
    const target = hash === '' ? null : document.getElementById(decodeURIComponent(hash.slice(1)))
    if (target === null) {
      window.scrollTo({ top: 0 })
      return
    }
    target.scrollIntoView()
  }, [pathname, hash, key])
  return null
}
