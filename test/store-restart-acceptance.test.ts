import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { storeProofs } from './store-restart-proofs.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const modulePrefix = 'github.com/baori-ai/baori/runtime/'

interface GoEvent {
  Action?: string
  Package?: string
  Test?: string
}

const proving = [...new Set(Object.values(storeProofs).flat())]
const packages = [...new Set(proving.map((name) => `./${dirname(name)}`))]
const names = [...new Set(proving.map((name) => name.slice(dirname(name).length + 1)))]

const results = new Promise<Map<string, string>>((resolve) => {
  execFile(
    'go',
    ['test', '-count=1', '-json', '-run', `^(${names.join('|')})$`, ...packages],
    { cwd: join(root, 'runtime'), maxBuffer: 64 * 1024 * 1024 },
    (_error, stdout) => {
      const found = new Map<string, string>()
      for (const line of stdout.split('\n')) {
        if (!line.startsWith('{')) continue
        const event = JSON.parse(line) as GoEvent
        if (event.Test === undefined || event.Test.includes('/')) continue
        if (!['pass', 'fail', 'skip'].includes(event.Action ?? '')) continue
        found.set(
          `${(event.Package ?? '').replace(modulePrefix, '')}/${event.Test}`,
          event.Action ?? '',
        )
      }
      resolve(found)
    },
  )
})

/** A proof passes; the Postgres proof may only report itself skipped when no server is named, never passed. */
const assertProven = async (id: string): Promise<void> => {
  const found = await results
  for (const name of storeProofs[id] ?? []) {
    const outcome = found.get(name)
    const skippable =
      name.includes('/postgres/') && process.env.BAORI_STORE_POSTGRES_URL === undefined
    assert.ok(
      outcome === 'pass' || (skippable && outcome === 'skip'),
      `${name} ${outcome ?? 'did not run'}`,
    )
  }
}

for (const id of Object.keys(storeProofs)) {
  void test(`${id}: the durable store proof passes`, () => assertProven(id))
}
