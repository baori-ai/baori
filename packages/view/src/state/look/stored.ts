/**
 * One preference kept in this browser's storage, shared by every part of the page that shows it: a change on
 * Settings reaches the player bar and the header at once, and the other way round. Every storage call is inside
 * try/catch, so blocked storage still lets a choice apply for the visit.
 */

export interface StoredPref<T> {
  readonly get: () => T
  /** Applies the value for the visit; false when the browser would not keep it. */
  readonly set: (value: T) => boolean
  readonly subscribe: (listener: () => void) => () => void
  /** False once a read or a write of this key failed. */
  readonly kept: () => boolean
}

export interface PrefShape<T> {
  readonly key: string
  readonly read: (raw: string | null) => T
  readonly write: (value: T) => string
}

export interface PrefPlace {
  readonly storage: () => Pick<Storage, 'getItem' | 'setItem'>
  /** Where another tab's write is heard, when there is a page around it. */
  readonly heard?: Pick<Window, 'addEventListener'> | undefined
}

const tried = <T>(run: () => T): { readonly ok: boolean; readonly value?: T } => {
  try {
    return { ok: true, value: run() }
  } catch {
    return { ok: false }
  }
}

export function storedPref<T>(
  { key, read, write }: PrefShape<T>,
  { storage, heard }: PrefPlace,
): StoredPref<T> {
  const listeners = new Set<() => void>()
  const first = tried(() => storage().getItem(key))
  let kept = first.ok
  let value = read(first.value ?? null)
  const tell = (): void => {
    for (const listener of listeners) listener()
  }
  heard?.addEventListener('storage', (event) => {
    if (event.key !== key) return
    value = read(event.newValue)
    tell()
  })
  return {
    get: () => value,
    set: (next) => {
      value = next
      kept = tried(() => {
        storage().setItem(key, write(next))
      }).ok
      tell()
      return kept
    },
    subscribe: (listener) => {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
    kept: () => kept,
  }
}
