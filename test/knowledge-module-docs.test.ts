import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const read = (file: string): string => readFileSync(join(root, file), 'utf8')
const knowledge = 'docs/modules/knowledge'

void test('AC-55: docs/modules/knowledge has its summary and feature pages, sits in the module map, and the guard, framework and living-view pages link to it', () => {
  for (const page of [
    'index/summary.md',
    'features/sync/business.md',
    'features/sync/technical.md',
    'features/sync/api.md',
  ]) {
    assert.ok(existsSync(join(root, knowledge, page)), `${page} is missing`)
  }
  const map = read('docs/instructions/rules/module-map.yml')
  assert.match(map, /- name: Knowledge\n {4}slug: knowledge\n/u)
  assert.match(map, /slug: sync\n/u)
  for (const module of ['guard', 'framework', 'living-view']) {
    assert.match(
      read(`docs/modules/${module}/index/summary.md`),
      /\(\.\.\/\.\.\/knowledge\/index\/summary\.md\)/u,
    )
  }
  for (const page of ['index/summary.md', 'features/sync/technical.md']) {
    const text = read(join(knowledge, page))
    for (const [, link] of text.matchAll(/\]\(([^)#]+)\)/gu)) {
      if (link === undefined || link.startsWith('http')) continue
      assert.ok(
        existsSync(join(root, knowledge, page, '..', link)),
        `${page} links to ${link}, which is missing`,
      )
    }
  }
})
