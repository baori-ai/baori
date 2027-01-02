/** baori --version, baori --help and baori <command> --help (issue 218). */
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { helpTable } from '../src/cli/help/table.js'
import { commandNames, main, type CliSeams } from '../src/cli/main.js'
import { keep } from './cli-support.js'

const own = fileURLToPath(new URL('..', import.meta.url))
const empty = mkdtempSync(join(tmpdir(), 'baori-help-'))
after(() => {
  rmSync(empty, { recursive: true, force: true })
})

/** Runs the built command in an empty folder, as a person who installed it does, with no setting of Baori. */
function baori(...args: string[]): { code: number | null; out: string; err: string } {
  const ran = spawnSync(process.execPath, [join(own, 'bin/baori.js'), ...args], {
    cwd: empty,
    encoding: 'utf8',
    env: { PATH: process.env.PATH },
  })
  return { code: ran.status, out: ran.stdout, err: ran.stderr }
}

/** Seams that fail the test as soon as a command reaches for one. */
const noSeams = new Proxy({} as CliSeams, {
  get: (_target, name) => {
    throw new Error(`the command started: it reached for ${String(name)}`)
  },
})

const hidden = ['hook:app-guard', 'hook:scrub', 'sandbox:check']

void test('AC-30: --version and -v print the installed version alone', () => {
  const { version } = JSON.parse(readFileSync(join(own, 'package.json'), 'utf8')) as {
    version: string
  }
  for (const args of [['--version'], ['-v'], ['--version', 'build']])
    assert.deepEqual(baori(...args), { code: 0, out: `${version}\n`, err: '' }, args.join(' '))
  assert.equal(baori('version').code, 1, 'the word version is no command')
})

void test('AC-31: --help, -h and help print one line for each command', () => {
  const { code, out, err } = baori('--help')
  assert.deepEqual({ code, err }, { code: 0, err: '' })
  for (const args of [['-h'], ['help'], ['help', 'deploy']])
    assert.deepEqual(baori(...args), { code, out, err }, args.join(' '))
  const lines = out.split('\n').filter((line) => /^ {2}baori /u.test(line))
  const shown = lines.map((line) => /^ {2}baori (\S+) {2,}\S+ \S+/u.exec(line)?.[1])
  assert.deepEqual(
    [...shown].sort(),
    commandNames()
      .filter((name) => !hidden.includes(name))
      .sort(),
  )
  assert.equal(shown.length, 52)
  const at = ['create', 'build', 'make:agent', 'connect', 'test', 'release', 'key:create']
  const order = [...at, 'subject:show', 'receipt', 'leave'].map((name) => shown.indexOf(name))
  assert.deepEqual(
    order,
    [...order].sort((a, b) => a - b),
  )
  for (const line of out.split('\n')) assert.ok(line.length <= 80, line)
})

void test('AC-32: help and the registered commands are in step', () => {
  assert.deepEqual([...helpTable.keys()].sort(), [...commandNames()].sort())
  const left = [...helpTable].filter(([, entry]) => entry.hidden !== undefined)
  assert.deepEqual(left.map(([name]) => name).sort(), hidden)
  for (const [name, entry] of left) assert.match(entry.hidden ?? '', /\w+ \w+ \w+/u, name)
})

void test('AC-33: --help of a command prints its usage and runs nothing', async (t) => {
  t.mock.method(globalThis, 'fetch', () => assert.fail('the command started: it made a call'))
  const given = [['--help'], ['-h'], ['one', '--to', 'two', '--yes', '--help', '--', 'three']]
  for (const name of commandNames())
    for (const rest of given) {
      const io = keep(empty)
      assert.equal(await main([name, ...rest], io, noSeams), 0, name)
      assert.deepEqual(io.errors, [], name)
      assert.match(`${io.lines[0] ?? ''} `, new RegExp(`^baori ${name} `, 'u'))
    }
  const correct = ['subject:correct', 'customer', 'c-1', '--record', 'a.b', '--text', '--help']
  const said = baori(...correct)
  assert.equal(said.code, 0, said.err)
  assert.match(said.out, /^baori subject:correct <kind> <id> --record /u)
  assert.deepEqual(readdirSync(empty), [])
})

void test('AC-33: --help after a lone -- is a word for the command, and a word that is no command has no help', async () => {
  const io = keep(empty)
  assert.equal(await main(['explain', '--', '--help'], io), 1)
  assert.match(io.errors[0] ?? '', /^baori explain takes one agent name\./u)
  assert.equal(await main(['launch', '--help'], io), 1)
  assert.match(io.errors[1] ?? '', /^launch is not a baori command\./u)
  assert.deepEqual(io.lines, [])
})
