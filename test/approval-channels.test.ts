import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const folders = [
  'runtime/internal/approvers',
  'runtime/internal/channels',
  'runtime/internal/channels/slack',
  'runtime/internal/channels/channeltest',
  'runtime/internal/engine',
  'runtime/internal/server',
  'packages/baori/src/approvers',
]

const sources = (folder: string): string[] =>
  readdirSync(join(root, folder)).filter(
    (name) => /\.(go|ts)$/u.test(name) && !/(_test\.go|\.test\.ts)$/u.test(name),
  )

void test('AC-13: the approval channel folders hold at most 12 source files and no em dash', () => {
  for (const folder of folders) {
    const files = sources(folder)
    assert.ok(files.length <= 12, `${folder} holds ${String(files.length)} source files`)
    for (const file of files) {
      const text = readFileSync(join(root, folder, file), 'utf8')
      assert.equal(
        text.includes(String.fromCodePoint(0x2014)),
        false,
        `${folder}/${file} holds an em dash`,
      )
    }
  }
})

void test('AC-1: the gates run the Go tests with the race detector and coverage', () => {
  const scripts = (
    JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
      scripts: Record<string, string>
    }
  ).scripts
  assert.match(scripts['test:go'] ?? '', /go test -race -cover/u)
  assert.match(scripts.test ?? '', /test:go/u)
})
