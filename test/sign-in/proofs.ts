import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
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

const gitIn = (cwd: string, ...args: string[]) => spawnSync('git', args, { cwd, encoding: 'utf8' })

/**
 * Why a comparison with the commit a change started from proves nothing here, or false when it
 * does. It does only while that commit is in this clone, the branch still starts at it, and the
 * branch is not yet in main, since later work may then change what it compared.
 */
export function baseWithheld(base: string, cwd: string = repo): string | false {
  const at = gitIn(cwd, 'rev-parse', '--verify', '--quiet', `${base}^{commit}`)
  if (at.status !== 0) return `the base commit ${base} is not in this clone`
  for (const main of ['origin/main', 'main']) {
    if (gitIn(cwd, 'rev-parse', '--verify', '--quiet', main).status !== 0) continue
    if (gitIn(cwd, 'merge-base', '--is-ancestor', 'HEAD', main).status === 0)
      return `HEAD is already in ${main}`
    if (gitIn(cwd, 'merge-base', 'HEAD', main).stdout.trim() !== at.stdout.trim())
      return `this branch no longer starts at ${base}`
  }
  return false
}
