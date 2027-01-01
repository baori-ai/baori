/** The app guard: what a session opened outside an app with its own settings may not reach (issue 195). */
import assert from 'node:assert/strict'
import { existsSync, readFileSync, rmSync, symlinkSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { Readable } from 'node:stream'
import { test } from 'node:test'

import { TOOLS_READING_IGNORED } from '../src/cli/hook/guard/app-guard-hook.js'
import { main } from '../src/cli/main.js'
import { called, ran, refusalOf, savedCase, withCase } from './app-guard-support.js'
import { keep } from './cli-support.js'
import { existingRepo, newProject, olderProject, type Repo, withRepo } from './create/repo-kinds.js'

const refusal = (repo: Repo): string =>
  `Nothing was read or changed. Open ${repo.app} in your AI tool to work on the agent.`
const caseRefusal = (repo: Repo): string =>
  `${refusal(repo)} Saved cases stay closed to the AI there too; only the case tools of Baori use them.`

type Call = readonly [string, Record<string, unknown>]

/** One sample call of each tool of each host that reaches a path, to read, search or change. */
const callsFor = (path: string): readonly Call[] => [
  ['Read', { file_path: path }],
  ['Edit', { file_path: path, old_string: 'a', new_string: 'b' }],
  ['Write', { file_path: path, content: 'b' }],
  ['NotebookEdit', { notebook_path: path, new_source: 'b' }],
  ['Grep', { pattern: 'needle', path }],
  ['Glob', { pattern: '**/*', path }],
  ['Bash', { command: `cat '${path}'` }],
  ['Bash', { command: `echo x > '${path}'` }],
  [
    'apply_patch',
    { command: `*** Begin Patch\n*** Update File: ${path}\n@@\n-a\n+b\n*** End Patch` },
  ],
  [
    'apply_patch',
    {
      command: `*** Begin Patch\n*** Update File: src/shop.ts\n*** Move to: ${path}\n*** End Patch`,
    },
  ],
]

const places = [
  ['', 'agents/'],
  ['services/billing', 'services/billing/agents/'],
] as const

for (const [below, where] of places)
  void test(`AC-84: from the top, from src/ and from above the repository, every tool that names ${where} or a file in it is refused with the folder to open`, () =>
    withRepo(
      () => existingRepo(below),
      (repo) => {
        for (const opened of [repo.top, join(repo.top, 'src'), dirname(repo.top)])
          for (const path of [
            repo.app,
            join(repo.app, 'package.json'),
            join(repo.app, 'app/new.ts'),
          ])
            for (const [tool, input] of callsFor(path))
              assert.equal(called(tool, input, { opened }), refusal(repo), `${tool} ${path}`)
      },
    ))

void test('AC-84: a session opened in agents/ or below it, and projects with their settings at the top, are refused nothing', async () => {
  const look = (repo: Repo, opened: string): void => {
    withCase(repo)
    for (const path of [join(repo.app, 'package.json'), join(repo.app, '.baori/cases', savedCase)])
      for (const [tool, input] of callsFor(path))
        assert.equal(called(tool, input, { opened }), undefined, `${tool} from ${opened}`)
    assert.equal(ran('grep -r needle .', opened), undefined)
    assert.equal(ran('cat agents/package.json', opened), undefined)
  }
  await withRepo(existingRepo, (repo) => {
    for (const opened of [repo.app, join(repo.app, 'app')]) look(repo, opened)
  })
  for (const make of [newProject, olderProject])
    await withRepo(make, (repo) => {
      for (const opened of [repo.top, repo.app, join(repo.top, '.paqad')]) look(repo, opened)
    })
})

/** The ways a path can be written from a folder. */
function waysTo(repo: Repo, path: string, from: string): string[] {
  symlinkSync(repo.app, join(repo.top, 'short'))
  symlinkSync(join(repo.app, 'app'), join(repo.top, 'deep'))
  const inside = relative(repo.app, path)
  const upper = join(repo.top, 'AGENTS', inside)
  return [
    path,
    relative(from, path),
    `./${relative(from, path)}`,
    join(repo.top, 'src', '..').concat('/src/../agents/', inside),
    join(repo.top, 'short', inside),
    `${repo.top}/deep/../${inside}`,
    ...(existsSync(upper) ? [upper] : []),
  ]
}

void test('AC-85: the app and a saved case are refused by an absolute path, a path with .., a link, other letter case and a relative path', () =>
  withRepo(existingRepo, (repo) => {
    const saved = withCase(repo)
    const from = join(repo.top, 'src')
    const ways = [
      ...waysTo(repo, join(repo.app, 'package.json'), from).map((way) => [way, refusal(repo)]),
    ]
    for (const way of [
      saved,
      relative(from, saved),
      `${repo.top}/short/.baori/cases/${savedCase}.yaml`,
    ])
      ways.push([way, caseRefusal(repo)])
    for (const [way = '', said] of ways)
      for (const [tool, input] of callsFor(way))
        assert.equal(called(tool, input, { opened: repo.top, cwd: from }), said, `${tool} ${way}`)
  }))

void test('AC-85: a shell command that first changes folder is refused, also when the session itself has moved into the app', () =>
  withRepo(existingRepo, (repo) => {
    for (const command of [
      'cd agents && cat package.json',
      'cd src && cat ../agents/package.json',
      'cd src; cd ..; cat agents/package.json',
      '(cd src && cat ../agents/package.json)',
      'pushd agents',
      `bash -lc "cd ${repo.top} && cat agents/package.json"`,
      'git -C agents log',
      'npm --prefix agents test',
    ])
      assert.equal(ran(command, repo.top), refusal(repo), command)
    const moved = { opened: repo.top, cwd: repo.app }
    for (const command of ['ls', 'cat package.json', 'cd app', 'cd .. && cat agents/package.json'])
      assert.equal(called('Bash', { command }, moved), refusal(repo), command)
    assert.equal(called('Bash', { command: 'cd ..' }, moved), undefined)
    assert.equal(called('Read', { file_path: 'package.json' }, moved), refusal(repo))
    const workdir = { command: 'cat package.json', workdir: 'agents' }
    assert.equal(called('Bash', workdir, { opened: repo.top }), refusal(repo))
  }))

void test('AC-87: with no app, in a new project and in an older one no call is refused, unreadable input included', async () => {
  const inputs = (repo: Repo): string[] => [
    'not json',
    '{}',
    '{"tool_name":"Bash","tool_input":{}}',
    ...callsFor(join(repo.top, 'agents', 'package.json')).map(([tool, input]) =>
      JSON.stringify({ cwd: repo.top, tool_name: tool, tool_input: input }),
    ),
    JSON.stringify({ cwd: repo.top, tool_name: 'Bash', tool_input: { command: 'grep -r x .' } }),
  ]
  const noApp = async (): Promise<Repo> => {
    const repo = await existingRepo()
    rmSync(repo.app, { recursive: true })
    return repo
  }
  for (const make of [noApp, newProject, olderProject])
    await withRepo(make, (repo) => {
      for (const stdin of inputs(repo))
        assert.equal(refusalOf(stdin, { cwd: repo.top, projectDir: repo.top }), undefined, stdin)
    })
})

void test('AC-87: the work of a team on its own code is not refused, also when a word in it is the name of the folder', () =>
  withRepo(existingRepo, (repo) => {
    withCase(repo)
    repo.write('src/agents/list.ts', 'export const list = []\n')
    const src = join(repo.top, 'src')
    for (const path of ['src/shop.ts', 'src/agents/list.ts', 'README.md'])
      for (const [tool, input] of callsFor(path))
        assert.equal(called(tool, input, { opened: repo.top }), undefined, `${tool} ${path}`)
    for (const command of [
      'ls',
      'npm test && git add src && git push origin agents',
      'git commit -m "Move the code of agents/ to src"',
      'git commit -m "$(cat <<\'EOF\'\nMove agents/ (the app)\nEOF\n)"',
      'gh pr create --title "agents/ moves" --body "See agents/"',
      'npm run build:agents',
      'curl https://shop.example/agents/list',
      'sed s/agents/x/ src/shop.ts > /dev/null 2>&1',
    ])
      assert.equal(ran(command, repo.top), undefined, command)
    for (const command of ['cat agents/list.ts', 'grep -r list agents'])
      assert.equal(ran(command, src), undefined, command)
  }))

const unread = /^Baori could not check this tool call, so it was stopped to be safe\./u

void test('AC-88: outside agents/ of an existing repository a call the hook cannot read is refused, never passed', () =>
  withRepo(existingRepo, (repo) => {
    for (const stdin of [
      '',
      'not json',
      'null',
      '{"tool_name":"Bash"}',
      '{"tool_name":"Bash","tool_input":{"command":7}}',
      '{"tool_name":"Read","tool_input":{}}',
      '{"tool_name":"Glob","tool_input":{}}',
      '{"tool_name":"apply_patch","tool_input":{"command":"no file here"}}',
      '{"tool_input":{"file_path":"src/shop.ts"}}',
    ])
      for (const cwd of [repo.top, join(repo.top, 'src')])
        assert.match(refusalOf(stdin, { cwd }) ?? 'passed', unread, stdin)
  }))

void test('AC-88: a fault inside the hook ends in a refusal in such a session, and in nothing where the guard has no work', () =>
  withRepo(existingRepo, async (repo) => {
    // A file where the folder of saved cases belongs: listing it fails inside the hook.
    repo.write('agents/.baori/cases', '')
    assert.match(ran('grep -r needle .', repo.top) ?? 'passed', unread)
    await withRepo(newProject, (fresh) => {
      fresh.write('agents/.baori/cases', '')
      assert.equal(ran('grep -r needle .', fresh.top), undefined)
    })
  }))

void test('AC-89: the marker agents/.baori/set-aside is refused from the top, and the settings in agents/ still deny it there', () =>
  withRepo(existingRepo, (repo) => {
    const marker = join(repo.app, '.baori/set-aside')
    for (const [tool, input] of callsFor(marker))
      assert.equal(called(tool, input, { opened: repo.top }), refusal(repo), tool)
    assert.equal(ran('touch agents/.baori/set-aside', repo.top), refusal(repo))
    const settings = JSON.parse(readFileSync(join(repo.app, '.claude/settings.json'), 'utf8')) as {
      permissions: { deny: string[] }
      sandbox: { filesystem: { denyWrite: string[] } }
    }
    assert.ok(settings.permissions.deny.includes('Edit(**/.baori/set-aside)'))
    assert.deepEqual(settings.sandbox.filesystem.denyWrite, ['**/.baori/set-aside'])
  }))

void test('AC-84: baori hook:app-guard answers Claude Code by the folder it opened and Codex by the folder of the call', () =>
  withRepo(existingRepo, async (repo) => {
    const call = { cwd: repo.app, tool_name: 'Bash', tool_input: { command: 'cat package.json' } }
    const was = process.env.CLAUDE_PROJECT_DIR
    process.env.CLAUDE_PROJECT_DIR = repo.top
    try {
      const said = async (host: string): Promise<string> => {
        const io = keep(repo.top)
        const stdin = Readable.from([JSON.stringify(call)])
        const code = await main(['hook:app-guard', host], io, {
          buildGuard: () => Promise.reject(new Error()),
          stdin,
        })
        assert.equal(code, 0)
        return io.lines.join('\n')
      }
      assert.match(await said('claude-code'), /"permissionDecision":"deny"/u)
      assert.equal(await said('codex'), '')
    } finally {
      if (was === undefined) delete process.env.CLAUDE_PROJECT_DIR
      else process.env.CLAUDE_PROJECT_DIR = was
    }
  }))

void test('AC-147: the search tools counted as reading ignored files are those a dated try has shown', () => {
  const record = readFileSync(
    join(import.meta.dirname, '../../../docs/design/spike-s1-sandbox.md'),
    'utf8',
  )
  const rows = [
    ...record.matchAll(
      /^\| Does the (\w+) tool skip files that git ignores\? +\| ([a-z ]+?) +\|/gmu,
    ),
  ]
  assert.deepEqual(rows.map((row) => row[1]).sort(), ['Glob', 'Grep'])
  const shown = rows.filter((row) => row[2] === 'not shown').map((row) => row[1])
  assert.deepEqual([...TOOLS_READING_IGNORED].sort(), shown.sort())
})
