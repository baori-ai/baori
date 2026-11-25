import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

const root = join(import.meta.dirname, '..')

interface Feature {
  readonly slug: string
  readonly source_paths?: readonly string[]
}

interface Module {
  readonly slug: string
  readonly source_paths?: readonly string[]
  readonly features?: readonly Feature[]
}

const modules = (): readonly Module[] =>
  (
    parse(readFileSync(join(root, 'docs/instructions/rules/module-map.yml'), 'utf8')) as {
      modules: Module[]
    }
  ).modules

const owns = (paths: readonly string[] | undefined, dir: string): boolean =>
  (paths ?? []).some((path) => dir === path || dir.startsWith(`${path}/`))

// @obligation AC-58
void test('AC-58: new folders have owners', () => {
  const owners: Record<string, { module: string; feature: string }> = {
    'packages/contract/src/signing': { module: 'contract', feature: 'signing' },
    'runtime/internal/dsse': { module: 'contract', feature: 'signing' },
    'runtime/internal/contract': { module: 'contract', feature: 'go-contract' },
  }
  for (const [dir, want] of Object.entries(owners)) {
    assert.ok(existsSync(join(root, dir)), `${dir} does not exist`)
    const module = modules().find((one) => one.slug === want.module)
    assert.ok(module !== undefined, `the module map has no ${want.module} module`)
    assert.ok(owns(module.source_paths, dir), `the ${want.module} module does not own ${dir}`)
    const feature = module.features?.find((one) => one.slug === want.feature)
    assert.ok(owns(feature?.source_paths, dir), `the ${want.feature} feature does not own ${dir}`)
  }
})
