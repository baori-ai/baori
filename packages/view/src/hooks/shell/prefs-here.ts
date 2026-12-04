import { prefsIn, type Prefs } from '../../state/look/prefs.js'

/** This page's four preferences, one shared copy, so Settings, the player bar and the header always agree. */
export const prefs: Prefs = prefsIn({
  storage: () => globalThis.localStorage,
  heard: typeof window === 'undefined' ? undefined : window,
})
