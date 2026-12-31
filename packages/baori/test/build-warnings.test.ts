import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { main } from '../src/cli/main.js'
import { copyOf, gitRepo, keep, said } from './cli-support.js'

/** The alpha agent of the fixture with this many lines: gates behind its two steps. */
const flowOf = (lines: number): string => `import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../src/index.js'
import { BigRead, Prints } from '../../tools/shop.js'

export default class Alpha extends Agent {
  override readonly input = z.strictObject({ size: z.number() })
  override readonly output = z.object({ said: z.string() })

  override flow(): AgentFlow {
    return this.step(Prints)
      .step(BigRead)
${Array.from({ length: lines - 2 }, (_, n) => `      .stopUnless('it is not ${String(n)}', (c) => c.input.size !== ${String(n)})\n        .as('gate${String(n)}')\n`).join('')}      .output((c) => ({ said: c.prints.said }))
  }
}
`

/** Builds a copy of the fixture project after a change, and gives its exit and what it printed. */
async function built(change: (root: string) => void) {
  const copy = copyOf('cli-shop')
  try {
    change(copy.root)
    const io = keep(copy.root)
    const exit = await main(['build', '--agent', 'alpha'], io)
    const wrote = existsSync(join(copy.root, '.baori/plans/alpha.json'))
    return { exit, wrote, lines: io.lines, errors: said(io.errors) }
  } finally {
    copy.drop()
  }
}

const longer = (lines: number) => (root: string) => {
  writeFileSync(join(root, 'app/agents/alpha/Alpha.ts'), flowOf(lines))
}

void test('AC-156: a flow of sixteen lines builds with one warning and one of fifteen with none', async () => {
  const long = await built(longer(16))
  assert.equal(long.exit, 0, long.errors)
  assert.equal(long.lines[0], 'alpha: no module, 16 steps, 1 warning')
  const warnings = long.lines.filter((line) => line.startsWith('warning: '))
  assert.deepEqual(warnings, [
    'warning: app/agents/alpha/Alpha.ts: The flow has 16 top-level steps, more than 15. Move part of it into a sub-agent so each flow stays short and clear.',
  ])
  const short = await built(longer(15))
  assert.equal(short.exit, 0)
  assert.deepEqual(short.lines, ['alpha: no module, 15 steps, 0 warnings'])
})

void test('AC-156: a real case that git tracks is refused naming the file, and nothing is written', async () => {
  const kept = '.baori/cases/refund-late.json'
  const refused = await built((root) => {
    gitRepo(root)
    mkdirSync(join(root, '.baori/cases'), { recursive: true })
    writeFileSync(join(root, '.gitignore'), '.baori/*\n')
    writeFileSync(join(root, kept), '{}\n')
    const added = spawnSync('git', ['add', '-f', kept], { cwd: root, stdio: 'ignore' })
    assert.equal(added.status, 0)
  })
  assert.equal(refused.exit, 1)
  assert.equal(refused.wrote, false)
  assert.match(refused.errors, /^\.baori\/cases\/refund-late\.json is tracked by git/u)
  assert.match(refused.errors, /Run git rm --cached \.baori\/cases\/refund-late\.json, commit/u)
})

void test('AC-156: a real case that git ignores stops no build', async () => {
  const ignored = await built((root) => {
    gitRepo(root)
    mkdirSync(join(root, '.baori/cases'), { recursive: true })
    writeFileSync(join(root, '.gitignore'), '.baori/*\n')
    writeFileSync(join(root, '.baori/cases/refund-late.json'), '{}\n')
  })
  assert.equal(ignored.exit, 0)
  assert.equal(ignored.wrote, true)
})
