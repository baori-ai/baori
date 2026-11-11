import { execFile, execFileSync } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { bin } from '../cli-harness.js'
import { repoProject, type Project } from '../cli-projects.js'

/** What a baori command did: its exit code and everything it printed. */
export interface Ran {
  readonly status: number | null
  readonly text: string
}

/** A copy of the connector-desk fixture as its own git work tree, with commands run on it. */
export interface DeskProject extends Project {
  readonly baori: (...args: string[]) => Promise<Ran>
  readonly git: (...args: string[]) => string
  readonly read: (file: string) => string
  readonly write: (file: string, text: string) => void
  readonly env: NodeJS.ProcessEnv
}

const config = (url: string, more: string): string =>
  `import { defineConnections, env } from 'baori'\n\n` +
  'export const connections = defineConnections({\n' +
  `  tracker: { driver: 'mcp', url: '${url}', token: env('TRACKER_TOKEN'), read: ['search-issues'] },\n` +
  `  desk: { driver: 'openapi', spec: 'specs/desk.json' },\n${more}})\n`

/** The process environment with no key of the fixture's connections in it. */
export function bareEnv(): NodeJS.ProcessEnv {
  const env = { ...process.env }
  for (const key of ['TRACKER_TOKEN', 'SLACK_BOT_TOKEN', 'STRIPE_API_KEY']) {
    Reflect.deleteProperty(env, key)
  }
  return env
}

/**
 * Copies the fixture, commits it, and points its tracker connection at a server when one is
 * given. Further connections are config source lines. A command runs beside this process, never
 * blocking it, since the server it may ask lives here.
 */
export function deskProject(url?: string, more = ''): DeskProject {
  const project = repoProject('connector-desk')
  const { root } = project
  const env = bareEnv()
  const git = (...args: string[]): string =>
    execFileSync('git', args, { cwd: root, encoding: 'utf8' })
  if (url !== undefined) writeFileSync(join(root, 'config/connections.ts'), config(url, more))
  git('init', '-q')
  git('add', '-A')
  git('-c', 'user.name=test', '-c', 'user.email=test@example.com', 'commit', '-q', '-m', 'start')
  return {
    ...project,
    env,
    git,
    read: (file) => readFileSync(join(root, file), 'utf8'),
    write: (file, text) => {
      writeFileSync(join(root, file), text)
    },
    baori: (...args) =>
      new Promise((resolve) => {
        const options = { cwd: root, env, encoding: 'utf8' as const }
        const child = execFile(process.execPath, [bin, ...args], options, (_error, out, err) => {
          resolve({ status: child.exitCode, text: `${out}${err}` })
        })
      }),
  }
}
