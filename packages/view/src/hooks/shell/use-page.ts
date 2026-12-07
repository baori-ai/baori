import { useSyncExternalStore } from 'react'

import { pageOf, type PageId } from '../../state/shell/pages.js'

const listenHash = (listener: () => void): (() => void) => {
  globalThis.addEventListener('hashchange', listener)
  return () => {
    globalThis.removeEventListener('hashchange', listener)
  }
}

const pageNow = (): PageId => pageOf(globalThis.location.hash)

/** The page the address hash names, from the fixed list; Back and a link to a page both work. */
export const usePage = (): PageId => useSyncExternalStore(listenHash, pageNow, pageNow)
