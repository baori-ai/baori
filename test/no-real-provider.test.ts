import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const goTests = (folder: string): string[] =>
  readdirSync(folder).flatMap((name) => {
    const path = join(folder, name)
    if (statSync(path).isDirectory()) return goTests(path)
    return name.endsWith('_test.go') ? [path] : []
  })

const REAL_SENDER = /(anthropic|openai|adapter)\.New\([^)]*http\.DefaultClient/
const REAL_KEY = /os\.Getenv\("(ANTHROPIC|OPENAI)_API_KEY"\)/

void test('AC-1: no Go test sends to a provider through a real client or reads a real provider key', () => {
  const files = goTests('runtime')
  assert.ok(files.length > 50)
  for (const file of files) {
    const text = readFileSync(file, 'utf8')
    assert.ok(!REAL_SENDER.test(text), `${file} sends to a provider through a real client`)
    assert.ok(!REAL_KEY.test(text), `${file} reads a real provider key`)
  }
})

void test('AC-1: each driver test reaches its model through a stub or a loopback httptest server', () => {
  for (const driver of ['anthropic', 'openai', 'local', 'chat']) {
    const folder = join('runtime/internal/models', driver)
    const texts = goTests(folder).map((file) => readFileSync(file, 'utf8'))
    assert.ok(texts.length > 0, `${driver} has tests`)
    assert.ok(
      /type stub struct|httptest\.NewServer/.test(texts.join('\n')),
      `${driver} tests use a stub or httptest`,
    )
  }
})
