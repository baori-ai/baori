import type { TabStore } from './key-hold.js'

const SLOT = 'baori.answerer'

/** The name the person gave as approvers.json has it, kept for the tab, or empty before they gave one. */
export const heldName = (store: TabStore | undefined): string => store?.getItem(SLOT) ?? ''

/** Keeps the person's approvers name for the tab, so the next card asks nothing. */
export const holdName = (name: string, store: TabStore | undefined): void => {
  store?.setItem(SLOT, name.trim())
}
