import { useEffect, useState } from 'react'
import { createPortal } from 'react-dom'

const NARROW = '(max-width: 900px)'

// Renders its children into the sidebar's #sidebar-filter slot (as in the client mockup). On a phone
// the sidebar is a closed sheet, so the filter stays in the page where the user can reach it. Without
// the Layout around it (tests, standalone render) it also renders in place.
export default function FilterSlot({ children }) {
  const [slot, setSlot] = useState(null)
  const [narrow, setNarrow] = useState(() => typeof window !== 'undefined' && window.matchMedia?.(NARROW).matches)
  useEffect(() => {
    setSlot(document.getElementById('sidebar-filter'))
    const mq = window.matchMedia?.(NARROW)
    if (!mq) return undefined
    const on = (e) => setNarrow(e.matches)
    mq.addEventListener('change', on)
    return () => mq.removeEventListener('change', on)
  }, [])
  return slot && !narrow ? createPortal(children, slot) : children
}
