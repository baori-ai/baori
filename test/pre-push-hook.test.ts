import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import {
  appendFileSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const check = join(root, 'scripts/check-pre-push-hook.mjs')
const lefthook = join(root, 'node_modules/.bin/lefthook')
const PAQAD_BLOCK = `# paqad-ai git-workflow
if command -v paqad-ai >/dev/null 2>&1; then paqad-ai git-workflow check-push || exit 1; fi
`

const inRepo = (use: (dir: string) => void): void => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-hook-'))
  try {
    execFileSync('git', ['init', '-q'], { cwd: dir })
    use(dir)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

const judge = (dir: string): { status: number | null; stderr: string } => {
  const { status, stderr } = spawnSync('node', [check, dir], { encoding: 'utf8' })
  return { status, stderr }
}

const hookIn = (dir: string): string => join(dir, '.git/hooks/pre-push')

const install = (dir: string): void => {
  writeFileSync(join(dir, 'lefthook.yml'), 'pre-push:\n  jobs:\n    - name: a\n      run: exit 1\n')
  execFileSync(lefthook, ['install'], { cwd: dir, stdio: 'ignore' })
}

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: this clone has nothing after lefthook in pre-push', () => {
  const { status, stderr } = judge(root)
  assert.equal(status, 0, stderr)
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: the hook lefthook writes passes, so the check tracks lefthook', () => {
  inRepo((dir) => {
    install(dir)
    assert.match(readFileSync(hookIn(dir), 'utf8'), /call_lefthook run "pre-push"/)
    const { status, stderr } = judge(dir)
    assert.equal(status, 0, stderr)
  })
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: the block paqad-ai update appends fails, and names the lines', () => {
  inRepo((dir) => {
    install(dir)
    appendFileSync(hookIn(dir), PAQAD_BLOCK)
    const { status, stderr } = judge(dir)
    assert.equal(status, 1, stderr)
    assert.ok(stderr.includes('paqad-ai git-workflow check-push'), stderr)
    assert.match(stderr, /no longer stops the push/)
    assert.match(stderr, /npx lefthook install --force/)
  })
})

for (const [what, line] of [
  ['a command', 'true\n'],
  ['an exit', 'exit 0\n'],
  ['a comment', '# later\n'],
] as const) {
  void test(`TD-01M6REMJCSJQWJV707ENGW9J4Z: ${what} after lefthook's call fails`, () => {
    inRepo((dir) => {
      install(dir)
      appendFileSync(hookIn(dir), line)
      assert.equal(judge(dir).status, 1)
    })
  })
}

void test("TD-01M6REMJCSJQWJV707ENGW9J4Z: blank lines after lefthook's call pass", () => {
  inRepo((dir) => {
    install(dir)
    appendFileSync(hookIn(dir), '\n\n')
    assert.equal(judge(dir).status, 0)
  })
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: lefthook install writes a clean hook over the block', () => {
  inRepo((dir) => {
    install(dir)
    appendFileSync(hookIn(dir), PAQAD_BLOCK)
    assert.equal(judge(dir).status, 1)
    execFileSync(lefthook, ['install', '--force'], { cwd: dir, stdio: 'ignore' })
    const { status, stderr } = judge(dir)
    assert.equal(status, 0, stderr)
  })
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: a hook that never runs lefthook fails', () => {
  inRepo((dir) => {
    mkdirSync(join(dir, '.git/hooks'), { recursive: true })
    writeFileSync(hookIn(dir), `#!/bin/sh\n${PAQAD_BLOCK}`)
    const { status, stderr } = judge(dir)
    assert.equal(status, 1)
    assert.match(stderr, /does not run lefthook/)
  })
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: a clone with no pre-push hook has nothing to check', () => {
  inRepo((dir) => {
    assert.equal(judge(dir).status, 0)
  })
})

void test('TD-01M6REMJCSJQWJV707ENGW9J4Z: the pre-commit job runs the check', () => {
  const config = readFileSync(join(root, 'lefthook.yml'), 'utf8')
  assert.match(config, /run: node scripts\/check-pre-push-hook\.mjs/)
})
