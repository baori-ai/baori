import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

const root = join(import.meta.dirname, '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

const GATES = [
  'format:check',
  'lint',
  'lint:go',
  'typecheck',
  'rules',
  'knip',
  'duplicates',
  'test:tap',
  'build',
]

interface Profile {
  readonly commands: Readonly<Record<string, string>>
}
interface Checks {
  readonly commands?: {
    readonly from_project_profile?: readonly string[]
    readonly extra?: Readonly<Record<string, string>>
  }
}

const profile = parse(read('.paqad/project-profile.yaml')) as Profile
const checks = parse(read('.paqad/configs/feature-development/checks.yaml')) as Checks

const ranByChecks = (): string[] => {
  const named = (checks.commands?.from_project_profile ?? []).map(
    (name) => profile.commands[name] ?? '',
  )
  return [...named, ...Object.values(checks.commands?.extra ?? {})]
}

void test('every gate script in package.json is one the checks stage runs', () => {
  const scripts = (JSON.parse(read('package.json')) as { scripts: Record<string, string> }).scripts
  const ran = ranByChecks()
  for (const gate of GATES) {
    assert.ok((scripts[gate] ?? '').length > 0, `package.json has no ${gate} script`)
    assert.ok(
      ran.some((command) => command.trim() === `npm run ${gate}`),
      `the checks stage does not run npm run ${gate}; add it to the project profile or checks.yaml`,
    )
  }
})

void test('every project profile command the checks stage names is mapped to a command', () => {
  for (const name of checks.commands?.from_project_profile ?? []) {
    assert.ok(
      (profile.commands[name] ?? '').trim().length > 0,
      `the project profile leaves ${name} empty`,
    )
  }
})
