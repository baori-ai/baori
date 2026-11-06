import assert from 'node:assert/strict'
import { existsSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { pathToFileURL } from 'node:url'

import { packageRoot } from './bundle-support.js'

const GATED = ['state', 'diagram', 'data']

const gatedFiles = (): string[] =>
  GATED.map((folder) => join(packageRoot, 'src', folder))
    .filter((folder) => existsSync(folder))
    .flatMap((folder) =>
      readdirSync(folder, { withFileTypes: true, recursive: true })
        .filter((entry) => entry.isFile() && /\.tsx?$/.test(entry.name))
        .map((entry) => join(entry.parentPath, entry.name)),
    )

void test('AC-12: every gated file is loaded, so an untested one counts against the floor', async () => {
  const files = gatedFiles()
  assert.ok(Array.isArray(files))
  for (const file of files) await import(pathToFileURL(file).href)
})
