import assert from 'node:assert/strict'
import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { buildWith } from '../src/cli/build/image/docker.js'
import type { RunTool, ToolResult } from '../src/cli/build/image/run-tool.js'

const ok = (stdout: string): ToolResult => ({ stdout, stderr: '', code: 0 })
const scratch = (): string => mkdtempSync(join(tmpdir(), 'baori-docker-'))

const request = (dir: string) => ({ contextDir: dir, dockerfileText: 'FROM x\n', tag: 'agent:1' })

void test('builds then reads the size and digest from the inspect output', async () => {
  const run: RunTool = (_name, run2) =>
    Promise.resolve(run2.args[0] === 'build' ? ok('') : ok('12345::sha256:abc'))
  const built = await buildWith(run)(request(scratch()))
  assert.equal(built.tag, 'agent:1')
  assert.equal(built.bytes, 12345)
  assert.equal(built.digest, 'sha256:abc')
})

void test('a failed docker build throws with what docker said', async () => {
  const run: RunTool = () => Promise.resolve({ stdout: '', stderr: 'no space', code: 1 })
  await assert.rejects(() => buildWith(run)(request(scratch())), /docker build failed: no space/)
})

void test('a failed inspect throws', async () => {
  const run: RunTool = (_name, run2) =>
    Promise.resolve(run2.args[0] === 'build' ? ok('') : { stdout: '', stderr: 'gone', code: 1 })
  await assert.rejects(() => buildWith(run)(request(scratch())), /reading the built image: gone/)
})
