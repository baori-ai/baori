import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { arch } from 'node:process'

import { installedHelperPath, thisLaptop, type Laptop } from '@baori/signer'

/** What the presence lines of doctor look at; a test gives its own computer, install location and released values. */
export interface PresenceCheck {
  readonly laptop?: Laptop
  readonly installed?: string | undefined
  readonly released?: Readonly<Record<string, string>>
}

const readIfThere = (path: string | undefined): Buffer | undefined => {
  try {
    return path === undefined ? undefined : readFileSync(path)
  } catch {
    return undefined
  }
}

/** The sha256 of each presence helper of this version of Baori, by system and processor, from the installed package. */
export function releasedHelpers(): Readonly<Record<string, string>> {
  const text = readFileSync(new URL('../../../presence-helpers.json', import.meta.url), 'utf8')
  return (JSON.parse(text) as { readonly helpers: Readonly<Record<string, string>> }).helpers
}

/**
 * The installed presence helper's sha256 beside the released one, or nothing when none is installed. It says what the
 * comparison does not cover: the signature Apple puts on a program is not checked yet.
 */
export function presenceLines({
  laptop = thisLaptop(),
  installed = installedHelperPath(laptop),
  released = releasedHelpers(),
}: PresenceCheck = {}): string[] {
  const program = readIfThere(installed)
  if (program === undefined) return []
  const digest = createHash('sha256').update(program).digest('hex')
  const wanted = released[`${laptop.platform}-${arch}`]
  const verdict =
    wanted === undefined
      ? 'this version of baori records no released helper to compare it with'
      : wanted === digest
        ? `the released one is the same`
        : `the released one is ${wanted}, so install the released helper again`
  const apple =
    laptop.platform === 'darwin' ? " Apple's own signature on it is not checked yet." : ''
  return [`Presence helper: sha256 ${digest}; ${verdict}.${apple}`]
}
