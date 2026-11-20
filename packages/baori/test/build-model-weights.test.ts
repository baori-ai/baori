import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { findModelArtifacts } from '../src/cli/build/image/model-weights.js'

const scratch = (): string => mkdtempSync(join(tmpdir(), 'baori-weights-'))

const big = (): Buffer => Buffer.alloc(51 * 1024 * 1024)

void test('an always-weight extension is flagged whatever its size', () => {
  const root = scratch()
  writeFileSync(join(root, 'model.safetensors'), 'x')
  const [first] = findModelArtifacts(root)
  assert.ok(first)
  assert.equal(first.kind, 'weight')
  assert.equal(first.path, 'model.safetensors')
})

void test('a large .bin is flagged and a small .bin is not', () => {
  const root = scratch()
  writeFileSync(join(root, 'weights.bin'), big())
  writeFileSync(join(root, 'tiny.bin'), 'small')
  const found = findModelArtifacts(root)
  assert.deepEqual(
    found.map((one) => one.path),
    ['weights.bin'],
  )
})

void test('a model server named in package.json is flagged', () => {
  const root = scratch()
  writeFileSync(join(root, 'package.json'), JSON.stringify({ dependencies: { vllm: '1.0.0' } }))
  const [first] = findModelArtifacts(root)
  assert.ok(first)
  assert.equal(first.kind, 'server')
  assert.match(first.detail, /vllm/)
})

void test('a model server named in go.mod is flagged', () => {
  const root = scratch()
  writeFileSync(join(root, 'go.mod'), 'module x\nrequire github.com/ollama/ollama v0.1.0\n')
  const [first] = findModelArtifacts(root)
  assert.ok(first)
  assert.equal(first.kind, 'server')
})

void test('node_modules is skipped so a dependency weight is not flagged', () => {
  const root = scratch()
  mkdirSync(join(root, 'node_modules', 'pkg'), { recursive: true })
  writeFileSync(join(root, 'node_modules', 'pkg', 'model.gguf'), 'x')
  assert.deepEqual(findModelArtifacts(root), [])
})

void test('a clean project with no manifests finds nothing', () => {
  const root = scratch()
  writeFileSync(join(root, 'README.md'), 'hello')
  mkdirSync(join(root, '.baori', 'plans'), { recursive: true })
  writeFileSync(join(root, '.baori', 'plans', 'refund.json'), '{}')
  assert.deepEqual(findModelArtifacts(root), [])
})
