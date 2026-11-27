import { randomBytes } from 'node:crypto'

import { dsseBundleOf, signEnvelopeWith, type PayloadType } from '@baori/contract/signing'

import { RoadError } from '../errors/road/road.js'
import { pinnedProject } from '../release/identity.js'
import type { RoadAnswer } from '../seams/road.js'
import { serverRefusalSentences, type ServerRefusalCode } from '../seams/server-refusals.js'
import type { SignerChoice } from '../seams/signer.js'

/** The five minutes a signed rollback or pull request works. */
export const requestWindowSeconds = 300

/** What a request is signed through. */
export interface SignThrough {
  readonly root: string
  readonly signer: SignerChoice
  readonly clock: () => Date
  readonly random?: (size: number) => Uint8Array
  readonly say: (line: string) => void
}

/** What is signed: its payload type, how its document is made at the signing time, and the sentence for a cancelled prompt. */
export interface Signing {
  readonly type: PayloadType
  readonly build: (now: Date) => object
  readonly cancelled?: string
}

const utc = (when: Date): string => when.toISOString().replace(/\.\d{3}Z$/u, 'Z')

/** The signed-at time and the time it stops working, in the form the contract reads. */
export function windowAt(now: Date): { issued_at: string; expires_at: string } {
  return {
    issued_at: utc(now),
    expires_at: utc(new Date(now.getTime() + requestWindowSeconds * 1000)),
  }
}

/** Opens the one strict presence prompt, signs the request and returns the bundle; a refusal of the prompt is `cancelled`. */
export async function signStrict(run: SignThrough, what: Signing): Promise<Uint8Array> {
  const { type, build, cancelled } = what
  const project = pinnedProject(run.root, {
    clock: run.clock,
    random: run.random ?? ((size) => new Uint8Array(randomBytes(size))),
    say: run.say,
  })
  const signer = await run.signer('strict', { root: run.root, id: project.id })
  const request = build(run.clock())
  try {
    const envelope = await signEnvelopeWith(type, Buffer.from(JSON.stringify(request)), [signer])
    return dsseBundleOf(envelope, signer.keyid)
  } catch (error) {
    if (cancelled === undefined) throw error
    throw new RoadError('road-refused', cancelled)
  }
}

/** Throws the server's refusal, with the plain run-again sentence when the request expired. */
export function throwIfRefused(answer: RoadAnswer, expired: ServerRefusalCode): void {
  if (answer.status < 400) return
  const sentence = answer.code === expired ? serverRefusalSentences[expired] : answer.sentence
  throw new RoadError('road-refused', sentence, answer.code)
}
