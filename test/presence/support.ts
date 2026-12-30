import type { KeyObject } from 'node:crypto'
import { join } from 'node:path'

import type { SignerHelperReply } from '@baori/contract'

/** The environment a run of a test build gets. */
export type Acting = Readonly<Record<string, string>>

interface Kit {
  ask: (program: string, line: string, env?: Acting) => Asked
  heldKey: (program: string, env: Acting) => { id: string; store?: string; key: KeyObject }
  runKit: (
    program: string,
    people: Readonly<Record<'confirms' | 'cancels' | 'waits' | 'empty' | 'untouched', Acting>>,
  ) => { store?: string; held: string[] }
  signLine: (keyId: string, change?: Readonly<Record<string, unknown>>) => string
  signedBy: (reply: SignerHelperReply, key: KeyObject) => boolean
}

/** One reply of a helper, how long it took in milliseconds and the line as it was written. */
export interface Asked {
  readonly reply: SignerHelperReply
  readonly took: number
  readonly output: string
}

interface Mac {
  buildMac: (build: { root: string; out: string; testBuild: boolean }) => string
  packMac: (pack: { program: string; out: string; version: string }) => string
}

interface Linux {
  buildLinux: (build: { root: string; out: string; testBuild: boolean }) => string
}

/** Set by the job of each platform: its helper tests must run there, so they fail where they would else be skipped. */
export const mustRun = process.env.BAORI_PRESENCE_REQUIRED === '1'

export const root = join(import.meta.dirname, '..', '..')
const scripts = join(root, 'scripts', 'presence')

export const kit = (await import(join(scripts, 'kit.mjs'))) as Kit
export const mac = (await import(join(scripts, 'mac.mjs'))) as Mac
export const linux = (await import(join(scripts, 'linux.mjs'))) as Linux

/** The code a helper refused with, or undefined when it did not. */
export const codeOf = ({ reply }: Asked): string | undefined => (reply.ok ? undefined : reply.code)
