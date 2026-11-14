import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { goProof, optInProof } from '../go-proofs/runner.js'

export const repo = fileURLToPath(new URL('../..', import.meta.url))

/** The Go tests of the sign-in package, the fixture, the executor and the guard command, by name. */
export const signin = (name: string): string => `internal/signin/${name}`
export const fixture = (name: string): string => `internal/connector/vendortest/${name}`
export const executor = (name: string): string => `internal/connector/${name}`
export const guard = (name: string): string => `cmd/guard/${name}`

/** A TypeScript test that proves a criterion: its file and its literal title. */
export interface TsProof {
  readonly file: string
  readonly title: string
}

/**
 * Gives a test body that passes only when each named Go test ran and passed and each TypeScript
 * test is in its file under its title, where the workspace's own npm test runs it. A Go name
 * under a postgres package may skip when no server is named.
 */
export function proven(
  names: readonly string[],
  typed: readonly TsProof[] = [],
): () => Promise<void> {
  const optIn = names.some((name) => name.includes('/postgres/'))
  const go = names.length === 0 ? undefined : (optIn ? optInProof : goProof)(...names)
  return async () => {
    for (const { file, title } of typed) {
      const text = readFileSync(join(repo, file), 'utf8')
      assert.ok(text.includes(title), `${file} holds no test titled "${title}"`)
    }
    await go?.()
  }
}
