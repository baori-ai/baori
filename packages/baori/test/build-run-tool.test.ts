import assert from 'node:assert/strict'
import { mkdtempSync, realpathSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { runTool } from '../src/cli/build/image/run-tool.js'

void test('runs a command and gives its stdout and a zero code', async () => {
  const got = await runTool('node', { args: ['-e', 'process.stdout.write("hi")'] })
  assert.equal(got.code, 0)
  assert.equal(got.stdout, 'hi')
})

void test('a failing command gives its code and stderr', async () => {
  const got = await runTool('node', {
    args: ['-e', 'process.stderr.write("boom");process.exit(3)'],
  })
  assert.equal(got.code, 3)
  assert.match(got.stderr, /boom/)
})

void test('a tool not on the PATH rejects naming it', async () => {
  await assert.rejects(() => runTool('baori-no-such-binary-xyz', { args: [] }), /not on your PATH/)
})

void test('extra environment reaches the tool', async () => {
  const got = await runTool('node', {
    args: ['-e', 'process.stdout.write(process.env.BAORI_T || "")'],
    env: { BAORI_T: 'bar' },
  })
  assert.equal(got.stdout, 'bar')
})

void test('the tool runs in the given folder', async () => {
  const dir = realpathSync(mkdtempSync(join(tmpdir(), 'baori-run-')))
  const got = await runTool('node', {
    args: ['-e', 'process.stdout.write(process.cwd())'],
    cwd: dir,
  })
  assert.equal(got.stdout, dir)
})

void test('input is written to the tool stdin', async () => {
  const got = await runTool('node', {
    args: [
      '-e',
      'let d="";process.stdin.on("data",c=>d+=c);process.stdin.on("end",()=>process.stdout.write(d))',
    ],
    input: 'xyz',
  })
  assert.equal(got.stdout, 'xyz')
})
