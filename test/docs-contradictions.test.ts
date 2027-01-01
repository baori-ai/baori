import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const read = (file: string): string => readFileSync(join(root, file), 'utf8')

/** Each page that said what the product does not do, with the words that said it. */
const wrong: Readonly<Record<string, readonly RegExp[]>> = {
  'docs/instructions/keys/README.md': [
    /put the new value in `BAORI_MEMORY_KEY`/u,
    /planned job of section 8\.3/u,
  ],
  'docs/drivers/server.md': [/placeholders today/u, /Until then every run/u],
  'docs/modules/living-view/features/view/technical.md': [/Runs live in the guard's memory/u],
  'docs/instructions/webhooks/README.md': [/live in the guard's memory/u],
  'packages/baori/src/errors/story/story-errors.ts': [/live in its memory/u],
  'docs/modules/framework/error-catalog.md': [/Runs live in its memory/u],
  'packages/baori/src/knowledge/Knowledge.ts': [/does not yet re-read/u],
  'docs/modules/framework/features/cli/api.md': [/^## `baori ship`/mu],
  'docs/instructions/stack/README.md': [/`baori ship` is an alias/u],
}

void test('AC-30: no corrected page says again what the product does not do', () => {
  for (const [file, lines] of Object.entries(wrong))
    for (const line of lines) assert.doesNotMatch(read(file), line, file)
})

void test('AC-30: the keys guide gives the key store rotation and warns against a new value of the memory key', () => {
  const guide = read('docs/instructions/keys/README.md')
  assert.match(guide, /The key store changes the memory key by itself, every 365 days/u)
  assert.match(guide, /Never put another value in `BAORI_MEMORY_KEY`/u)
  assert.match(guide, /refuses to start and names the key `s1:env-live`/u)
})

const pinned = ['github.com/go-sql-driver/mysql', 'github.com/sigstore/sigstore-go'] as const
const versionPages = [
  'docs/instructions/rules/baori/constitution.md',
  'docs/instructions/rules/rule-script-map.yml',
  'docs/instructions/stack/README.md',
  'docs/instructions/architecture/README.md',
  'docs/modules/connectors/features/mysql/technical.md',
  'docs/modules/guard/index/summary.md',
] as const

void test('AC-30: every page that pins a Go module names the version runtime/go.mod has', () => {
  const held = read('runtime/go.mod')
  for (const module of pinned) {
    const version = new RegExp(`${module} (v[0-9.]+)`, 'u').exec(held)?.[1]
    assert.ok(version !== undefined, module)
    for (const page of versionPages) {
      const said = new RegExp(`\`${module}\`(?: pinned at)? (v[0-9.]+[0-9])`, 'gu')
      for (const [, named] of read(page).matchAll(said)) assert.equal(named, version, page)
    }
  }
})
