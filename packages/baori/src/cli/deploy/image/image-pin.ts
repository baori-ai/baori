import { failed, step, type Steps } from './aws-steps.js'
import type { Migration, PinBundle } from '../release/release-record.js'

const digestAtEnd = /@(sha256:[0-9a-f]{64})$/u

/** The runtime pin Go checked with the release key: the pin, its runtime digest, its signed bundle and any migration. */
export interface Pinned {
  readonly pin: string
  readonly runtime: string
  readonly bundle: PinBundle
  readonly migration?: Migration | undefined
}

/** The runtime pin Go checked with the release key, and the digest the customer's base image variable may name. */
export async function pinned(steps: Steps, named: string, variable: string): Promise<Pinned> {
  const said = await step(steps, ['--print-pin'])
  const pin = said.pin ?? ''
  const runtime = digestAtEnd.exec(pin)?.[1]
  const at = { step: 'print the runtime pin', code: 'pin-unreadable' }
  if (runtime === undefined) throw failed(steps, at, 'the pin is not repository@sha256:<64 hex>')
  if (said.pin_bundle?.image !== pin)
    throw failed(steps, at, 'the pin came without its release-signed pin bundle')
  const bound = digestAtEnd.exec(named)?.[1]
  if (bound !== undefined && bound !== runtime)
    throw failed(
      steps,
      { step: 'check the base image', code: 'base-image-not-pin' },
      `${variable} names a digest that is not the pinned runtime`,
    )
  return { pin, runtime, bundle: said.pin_bundle, migration: said.schema }
}
