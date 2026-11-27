/**
 * The trusted root on the road (ruling 3): the laptop holds the Sigstore trusted root @baori/contract ships, names it
 * in every desired state and offers it to the server first. The server takes it only when its own serial is lower;
 * a server holding the same or a newer root keeps its own and the send goes on.
 */
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

import { loadTrustedRoot, type LoadedRoot } from '@baori/contract/signing'

import { roadError } from '../errors/road/road.js'
import { releaseInputBroken } from '../release/release-errors.js'
import type { RoadClient } from '../seams/road.js'

const shippedRootFile = '@baori/contract/trust/sigstore-trusted-root.json'
/** The server's answer to a root no newer than the one it holds. */
const keepsItsOwn = 'root-lower-serial'

/** The Sigstore trusted root @baori/contract ships, read from its exact bytes. */
export function shippedRoot(
  resolve: (name: string) => string = (name) => import.meta.resolve(name),
): LoadedRoot {
  let loaded
  try {
    loaded = loadTrustedRoot(readFileSync(fileURLToPath(resolve(shippedRootFile))))
  } catch {
    loaded = undefined
  }
  if (loaded?.ok !== true)
    throw releaseInputBroken(shippedRootFile, 'it is not a trusted root file')
  return loaded.root
}

/** Offers the root to the server; any refusal other than "the server holds the same or newer" stops the send. */
export async function offerRoot(
  client: Pick<RoadClient, 'putTrustedRoot'>,
  root: LoadedRoot,
  say: (line: string) => void,
): Promise<void> {
  const answer = await client.putTrustedRoot(root.digest, root.bytes)
  if (answer.status === 201) {
    say(`The server now holds trusted root ${String(root.serial)}.`)
    return
  }
  if (answer.status < 400 || answer.code === keepsItsOwn) return
  throw roadError('road-refused', answer.sentence, answer.code)
}
