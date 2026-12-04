import { useSyncExternalStore } from 'react'

import type { StoredPref } from '../../state/look/stored.js'

/** One shared preference as React reads it: every part of the page that shows it changes together. */
export const useStored = <T>(pref: StoredPref<T>): T =>
  useSyncExternalStore(pref.subscribe, pref.get, pref.get)
