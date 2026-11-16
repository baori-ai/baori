import { useEffect, useState } from 'react'

import { keyHold, type KeyState } from '../data/key-hold.js'

/**
 * Whether the page asks for a key, and how to give one. A given key is tried on the guard before the page stops
 * asking, so a refused key leaves the form up with what was typed and the guard's sentence.
 */
export function useKey(
  refresh: () => Promise<void>,
): KeyState & { readonly give: (key: string) => Promise<void> } {
  const [state, setState] = useState<KeyState>(keyHold().status())
  useEffect(() => keyHold().listen(setState), [])
  return {
    ...state,
    give: async (key) => {
      keyHold().hold(key)
      await refresh()
      keyHold().settle()
    },
  }
}
