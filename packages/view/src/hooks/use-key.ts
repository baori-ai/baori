import { useEffect, useState } from 'react'

import { keyHold, type KeyState } from '../data/key-hold.js'

/** Whether the page asks for a key, and how to give one. */
export function useKey(
  refresh: () => Promise<void>,
): KeyState & { readonly give: (key: string) => void } {
  const [state, setState] = useState<KeyState>(keyHold().status())
  useEffect(() => keyHold().listen(setState), [])
  return {
    ...state,
    give: (key) => {
      keyHold().give(key)
      void refresh()
    },
  }
}
