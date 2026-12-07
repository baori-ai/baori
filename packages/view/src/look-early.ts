import {
  applyLook,
  computerReduces,
  REDUCE_QUERY,
  safeRead,
  storedLook,
} from './state/look/look.js'

/**
 * The pre-paint script: a classic same-origin file the page loads first in its head, so the stored theme and motion
 * are on the root before anything paints. It runs under the view's policy as it is, with no inline script.
 */
const media =
  typeof globalThis.matchMedia === 'function'
    ? (query: string): MediaQueryList => globalThis.matchMedia(query)
    : undefined

const apply = (): void => {
  applyLook(
    document.documentElement,
    storedLook({
      read: safeRead(() => globalThis.localStorage),
      reduces: () => computerReduces(media),
    }),
  )
}

apply()
media?.(REDUCE_QUERY).addEventListener('change', apply)
