import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, realpathSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { buildProject } from '../src/cli/build/build-project.js'
import { compileAgent } from '../src/compile/compile-agent.js'
import { loadProject } from '../src/project/load-project.js'
import { within } from './config-support.js'
import { deskFiles } from './grant-support.js'

const desk = deskFiles({ tools: [{ name: 'LookupOrder' }] })

const withConfig = (source: string): Record<string, string> => ({
  ...desk,
  'baori.config.ts': source,
})

const marked = (): unknown => Reflect.get(globalThis, 'baoriConfigRan')

void test('AC-18: a baori.config.ts whose top level writes outside the project is refused with ERR_ACCESS_DENIED, and nothing is written', async () => {
  const outside = realpathSync(mkdtempSync(join(tmpdir(), 'baori-outside-')))
  const target = join(outside, 'written.txt')
  const source = [
    "import { writeFileSync } from 'node:fs'",
    `writeFileSync(${JSON.stringify(target)}, 'no')`,
    "export const config = { namespace: 'acme' }",
    '',
  ].join('\n')
  try {
    await within(withConfig(source), async (root) => {
      await assert.rejects(buildProject(root), (error: Error & { code?: string }) => {
        assert.equal(error.code, 'config-file-failed')
        assert.match(error.message, /baori\.config\.ts failed: ERR_ACCESS_DENIED/u)
        return true
      })
    })
    assert.equal(existsSync(target), false)
  } finally {
    rmSync(outside, { recursive: true, force: true })
  }
})

void test('AC-19: a baori.config.ts that reads process.env.SOME_NAME fails the build with the catalog code, naming SOME_NAME', async () => {
  const source = "export const config = { namespace: process.env.SOME_NAME ?? 'acme' }\n"
  await within(withConfig(source), async (root) => {
    await assert.rejects(buildProject(root), (error: Error & { code?: string }) => {
      assert.equal(error.code, 'config-reads-env')
      assert.match(error.message, /environment variable SOME_NAME/u)
      return true
    })
  })
})

void test('FR-12: asking whether a name is set, or listing the environment, is a read too', async () => {
  const sources: [string, RegExp][] = [
    ["export const config = { namespace: 'OTHER' in process.env ? 'a' : 'b' }\n", /OTHER/u],
    [
      'export const config = { namespace: String(Object.keys(process.env).length) }\n',
      /every name/u,
    ],
  ]
  for (const [source, said] of sources) {
    await within(withConfig(source), async (root) => {
      await assert.rejects(buildProject(root), (error: Error & { code?: string }) => {
        assert.equal(error.code, 'config-reads-env')
        assert.match(error.message, said)
        return true
      })
    })
  }
})

void test('FR-11: the config export reaches the plan as data, and the calling process never imports baori.config.ts', async () => {
  const source =
    "Reflect.set(globalThis, 'baoriConfigRan', true)\nexport const config = { namespace: 'acme' }\n"
  await within(withConfig(source), async (root) => {
    const built = await buildProject(root)
    assert.equal(built.plans[0]?.namespace, 'acme')
    assert.equal((await compileAgent({ root, agent: 'desk' })).namespace, 'acme')
    assert.deepEqual((await loadProject(root)).config, {})
    assert.equal(marked(), undefined)
  })
})

void test('FR-11: a config export that is not plain data, or still holds connections, is refused', async () => {
  const cases: [string, string, RegExp][] = [
    ['export const config = { namespace: () => 1 }\n', 'config-not-data', /it holds a function/u],
    ['export const config = [1]\n', 'config-not-data', /it is not an object/u],
    ['export const config = { connections: {} }\n', 'connections-in-config', /connections block/u],
  ]
  for (const [source, code, said] of cases) {
    await within(withConfig(source), async (root) => {
      await assert.rejects(buildProject(root), (error: Error & { code?: string }) => {
        assert.equal(error.code, code)
        assert.match(error.message, said)
        return true
      })
    })
  }
})
