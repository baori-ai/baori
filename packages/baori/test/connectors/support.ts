import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import type { McpGuard } from '../../src/connectors/mcp/guard-mcp.js'
import type { ListedTool } from '../../src/connectors/mcp/pin-file.js'
import { main } from '../../src/cli/main.js'
import { copyOf, fakeGuardBinary, gitRepo, keep, said } from '../cli-support.js'

/** What the fake guard saw of one `guard mcp` run: its words, its whole environment and its input. */
export interface Seen {
  readonly verb: string
  readonly file: string
  readonly names: readonly string[]
  readonly env: Readonly<Record<string, string>>
  readonly input: string
}

/** A fake guard binary in its own scratch folder, answering `guard mcp` from a script. */
export interface FakeMcp {
  readonly scratch: string
  readonly binary: string
  readonly guard: (keys?: Readonly<Record<string, string>>) => McpGuard
  readonly answers: (script: Readonly<Record<string, unknown>>) => void
  readonly seen: () => Seen[]
  readonly drop: () => void
}

export const listed = (...tools: ListedTool[]): object => ({
  ok: true,
  listing: { protocol: '2025-06-18', tools },
})

export const failing = (kind: string, message = `connection tracker: ${kind}`): object => ({
  ok: false,
  kind,
  message,
})

export function fakeMcp(script: Readonly<Record<string, unknown>> = {}): FakeMcp {
  const scratch = mkdtempSync(join(tmpdir(), 'baori-mcp-'))
  const binary = fakeGuardBinary(scratch)
  const file = join(scratch, 'mcp.json')
  const answers = (next: Readonly<Record<string, unknown>>): void => {
    writeFileSync(`${file}.next`, JSON.stringify(next))
    renameSync(`${file}.next`, file)
  }
  answers(script)
  return {
    scratch,
    binary,
    answers,
    guard: (keys = {}) => ({ binary, connections: join(scratch, 'connections.json'), keys }),
    seen: () =>
      existsSync(`${file}.seen`)
        ? readFileSync(`${file}.seen`, 'utf8')
            .trim()
            .split('\n')
            .map((line) => JSON.parse(line) as Seen)
        : [],
    drop: () => {
      rmSync(scratch, { recursive: true, force: true })
    },
  }
}

export const search: ListedTool = {
  name: 'search_issues',
  description: 'Finds issues by a text query.',
  inputSchema: { type: 'object', required: ['query'], properties: { query: { type: 'string' } } },
  outputSchema: {
    type: 'object',
    required: ['issues'],
    properties: { issues: { type: 'array', items: { type: 'string' } } },
  },
}

export const create: ListedTool = {
  name: 'create_issue',
  description: 'Opens an issue.',
  inputSchema: { type: 'object', required: ['title'], properties: { title: { type: 'string' } } },
}

const trackerConfig = (settings: string, more: string): string =>
  `import { defineConnections, env } from '../../../../src/index.js'\n\n` +
  `export const c = defineConnections({ tracker: { driver: 'mcp', ` +
  `url: 'https://mcp.tracker.example/mcp', token: env('TRACKER_TOKEN')${settings} }${more} })\n`

/** A built command's exit code and what it printed. */
export interface Ran {
  readonly code: number
  readonly out: string
  readonly err: string
}

/** A copy of the cli-shop project with one mcp connection, its own git work tree and a fake guard. */
export interface TrackerProject {
  readonly root: string
  readonly fake: FakeMcp
  readonly build: () => Promise<Ran>
  readonly run: (...args: string[]) => Promise<Ran>
  readonly key: (value?: string) => void
  readonly pin: () => string | undefined
  readonly drop: () => void
}

/** A second mcp connection for a project, as config source. */
export const board = `, board: { driver: 'mcp', url: 'https://mcp.board.example/mcp', token: env('BOARD_TOKEN') }`

export function trackerProject(settings = '', more = ''): TrackerProject {
  const copy = copyOf('cli-shop')
  const { root } = copy
  const fake = fakeMcp()
  gitRepo(root)
  mkdirSync(join(root, 'config'))
  writeFileSync(join(root, 'config/connections.ts'), trackerConfig(settings, more))
  writeFileSync(join(root, '.gitignore'), '.baori/*\n!.baori/pinned/\n.env\n')
  const key = (value = 'fake-key'): void => {
    writeFileSync(
      join(root, '.env'),
      value === '' ? '' : `TRACKER_TOKEN=${value}\nBOARD_TOKEN=${value}\n`,
    )
  }
  key()
  const file = join(root, '.baori/pinned/tracker.json')
  const run = async (...args: string[]): Promise<Ran> => {
    const io = keep(root)
    const seams = { buildGuard: () => Promise.resolve(fake.binary) }
    const code = await main(args, io, seams)
    return { code, out: io.lines.join('\n'), err: said(io.errors) }
  }
  return {
    root,
    fake,
    key,
    pin: () => (existsSync(file) ? readFileSync(file, 'utf8') : undefined),
    build: () => run('build'),
    run,
    drop: () => {
      fake.drop()
      copy.drop()
    },
  }
}
