import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import type { Release } from '../../src/cli/deploy/release/release-record.js'

export const repo = '123456789012.dkr.ecr.eu-west-3.amazonaws.com/my-agent'
export const runtimeOf = (n: number): string => `sha256:${(15 - n).toString(16).repeat(64)}`
export const digestOf = (n: number): string => `sha256:${n.toString(16).repeat(64)}`

/** A kept release whose signed payload really binds its digest and runtime, with fake keys and signatures. */
export function releaseOf(n: number, extra: Partial<Release> = {}): Release {
  const digest = digestOf(n)
  const runtimeDigest = runtimeOf(1)
  const payload = JSON.stringify({
    critical: {
      identity: { 'docker-reference': repo },
      image: { 'docker-manifest-digest': digest },
      type: 'cosign container image signature',
    },
    optional: { 'baori.runtime-digest': runtimeDigest },
  })
  return {
    image: `${repo}@${digest}`,
    digest,
    runtimeDigest,
    payload: Buffer.from(payload).toString('base64'),
    signature: `fake-signature-${String(n)}`,
    publicKey: 'fake-public-key',
    pinBundle: {
      image: `${repo}@${runtimeDigest}`,
      payload: Buffer.from('fake-pin-payload').toString('base64'),
      signature: 'fake-pin-signature',
    },
    at: `2026-11-${String(n + 10)}T10:00:00.000Z`,
    ...extra,
  }
}

/** A temporary project folder and how to drop it. */
export function folder(): { root: string; drop: () => void } {
  const root = mkdtempSync(join(tmpdir(), 'baori-releases-'))
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}
