import { DEV_KEY } from './key.js'

const SLOT = 'baori.key'

/** Where a key may be kept for the tab: sessionStorage or a stand-in. Never localStorage, a cookie or the URL. */
export interface TabStore {
  getItem(name: string): string | null
  setItem(name: string, value: string): void
  removeItem(name: string): void
}

/** What the page says about the key: whether it asks for one, and the guard's refusal when it does. */
export interface KeyState {
  readonly asking: boolean
  readonly sentence?: string
}

/**
 * The one key of the page. It starts as the dev key, which a fakes guard accepts and asks nothing.
 * When the guard refuses, it forgets the key and asks once for another, holding it for the tab only.
 */
export class KeyHold {
  private key: string
  private state: KeyState = { asking: false }
  private readonly heard = new Set<(state: KeyState) => void>()
  private readonly store: TabStore | undefined

  constructor(store?: TabStore) {
    this.store = store
    const kept = store?.getItem(SLOT) ?? null
    this.key = kept ?? DEV_KEY
  }

  current(): string {
    return this.key
  }

  status(): KeyState {
    return this.state
  }

  /** The guard refused the key: forget it and ask, with the guard's sentence. */
  refused(sentence: string): void {
    this.store?.removeItem(SLOT)
    this.key = ''
    this.tell({ asking: true, sentence })
  }

  /** A person gave a key: hold it for the tab and stop asking. */
  give(key: string): void {
    this.hold(key)
    this.settle()
  }

  /** A person gave a key to try: hold it for the tab, still asking until the guard has taken it. */
  hold(key: string): void {
    this.key = key.trim()
    this.store?.setItem(SLOT, this.key)
  }

  /** The guard took the held key, or refused it while it was tried: stop asking only when it was taken. */
  settle(): void {
    if (this.key !== '') this.tell({ asking: false })
  }

  listen(hear: (state: KeyState) => void): () => void {
    this.heard.add(hear)
    return () => {
      this.heard.delete(hear)
    }
  }

  private tell(state: KeyState): void {
    this.state = state
    for (const hear of this.heard) hear(state)
  }
}

/** The tab's sessionStorage where the page has one; never localStorage, a cookie or the URL. */
export const tabStoreOf = (scope: { readonly sessionStorage?: TabStore }): TabStore | undefined =>
  scope.sessionStorage

let pageHold: KeyHold | undefined

/** The page's hold, made on first use. */
export const keyHold = (): KeyHold => (pageHold ??= new KeyHold(tabStoreOf(globalThis)))
