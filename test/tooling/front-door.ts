import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

import { parse } from 'yaml'

export const root = fileURLToPath(new URL('../..', import.meta.url))
export const read = (file: string): string => readFileSync(join(root, file), 'utf8')

/** The section of the text under the level-two heading, up to the next one. */
export const section = (text: string, heading: string): string => {
  const start = text.indexOf(`\n## ${heading}\n`)
  assert.ok(start >= 0, `no "## ${heading}" section`)
  const end = text.indexOf('\n## ', start + 1)
  return text.slice(start, end < 0 ? undefined : end)
}

/** The example projects the framework package ships, by folder name. */
export const shipped = async (): Promise<string[]> =>
  (
    (await import(pathToFileURL(join(root, 'packages/baori/scripts/ship-examples.mjs')).href)) as {
      examples: string[]
    }
  ).examples

interface ApprovalOf {
  readonly approvers: readonly string[]
}

/** The approvals of an example's agents, by key, as its agent.yaml files declare them. */
export const approvalsOf = (example: string): Map<string, ApprovalOf> => {
  const files = execFileSync('git', ['ls-files', `examples/${example}/agents/app/**/agent.yaml`], {
    cwd: root,
    encoding: 'utf8',
  })
  const declared = files
    .split('\n')
    .filter((file) => file !== '')
    .map((file) => parse(read(file)) as { approvals?: Record<string, ApprovalOf> })
  return new Map(declared.flatMap(({ approvals }) => Object.entries(approvals ?? {})))
}
