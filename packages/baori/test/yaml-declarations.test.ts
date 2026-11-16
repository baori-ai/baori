import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'
import { test } from 'node:test'

import { YAMLParseError } from 'yaml'

import { BuildError, type CatalogCode } from '../src/index.js'
import { readSpec } from '../src/connectors/openapi/read-spec.js'
import { loadProject } from '../src/project/load-project.js'
import { yamlOf } from '../src/project/yaml-text.js'
import { within } from './config-support.js'

const manifestFile = 'app/agents/solo/agent.yaml'
const brokenManifest = 'agent: solo\nsteps: [a, b\n'
const brokenSpec = 'openapi: 3.1.0\npaths: {a: 1\n'

const silenced = <T>(run: () => T): { readonly value: T; readonly warned: number } => {
  const emit = process.emitWarning.bind(process)
  const warn = console.warn
  let warned = 0
  process.emitWarning = () => {
    warned += 1
  }
  console.warn = () => {
    warned += 1
  }
  try {
    return { value: run(), warned }
  } finally {
    process.emitWarning = emit
    console.warn = warn
  }
}

const thrown = (run: () => unknown, code: CatalogCode): BuildError => {
  const { value } = silenced(() => {
    try {
      run()
    } catch (error) {
      return error
    }
    return undefined
  })
  assert.ok(value instanceof BuildError, 'a BuildError is thrown')
  assert.equal(value.code, code, value.message)
  return value
}

const catalogRow = (code: string): string | undefined =>
  readFileSync(
    join(import.meta.dirname, '../../../docs/modules/framework/error-catalog.md'),
    'utf8',
  )
    .split('\n')
    .find((line) => line.includes(`\`${code}\``))

void test('AC-6: a BuildError rethrown with a cause keeps the caught error as its cause', () => {
  const caught = new Error('the parser stopped')
  assert.equal(new BuildError('invalid-manifest', 'Broken.', { cause: caught }).cause, caught)
  assert.equal(new BuildError('invalid-manifest', 'Broken.').cause, undefined)
})

void test('AC-3: a malformed agent.yaml is an invalid manifest naming the file, line and column', () =>
  within({ [manifestFile]: brokenManifest }, async (root) => {
    const project = await loadProject(root)
    const { value: error, warned } = silenced(() =>
      thrown(() => project.manifest('solo'), 'invalid-manifest'),
    )
    assert.ok(error.message.startsWith(`${manifestFile} `), error.message)
    assert.match(error.message, /line 3, column 1\b/)
    assert.ok(error.cause instanceof YAMLParseError)
    assert.equal(error.message.includes('[a, b'), false)
    assert.equal(warned, 0)
  }))

void test('AC-4: an empty YAML file or one with only a warning parses with no error and no output', () => {
  const refuse = (): BuildError => new BuildError('invalid-manifest', 'Unexpected.')
  assert.deepEqual(
    silenced(() => yamlOf('', refuse)),
    { value: null, warned: 0 },
  )
  assert.deepEqual(
    silenced(() => yamlOf('a: !unknown 1\n', refuse)),
    { value: { a: '1' }, warned: 0 },
  )
  assert.deepEqual(
    silenced(() => yamlOf('%YAML 1.3\n---\na: 1\n', refuse)),
    { value: { a: 1 }, warned: 0 },
  )
})

void test('AC-29: a broken agent.yaml and a broken OpenAPI spec name file, line and column alike', () =>
  within({ [manifestFile]: brokenManifest, 'specs/desk.yaml': brokenSpec }, async (root) => {
    const project = await loadProject(root)
    const manifest = thrown(() => project.manifest('solo'), 'invalid-manifest')
    const spec = thrown(
      () => readSpec(root, 'desk', 'specs/desk.yaml'),
      'connector-spec-unreadable',
    )
    const shape = /does not parse as YAML at line 3, column 1\b/
    assert.match(manifest.message, shape)
    assert.match(spec.message, shape)
    assert.ok(manifest.message.includes(`${manifestFile} `))
    assert.ok(spec.message.includes('specs/desk.yaml '))
    for (const code of ['invalid-manifest', 'connector-spec-unreadable']) {
      const row = catalogRow(code)
      assert.ok(row?.includes('line') === true && row.includes('column'), code)
    }
  }))

const chainOf = (error: unknown): string[] => {
  const texts: string[] = []
  let current: unknown = error
  while (current instanceof Error) {
    texts.push(current.message, String(current.stack))
    current = current.cause
  }
  return texts
}

void test('AC-3: a broken agent.yaml or OpenAPI spec echoes no source text in the message or cause', () => {
  const secretManifest = 'agent: solo\ntoken: sk-live-SECRET\nsteps: [a, b\n'
  const secretSpec = 'openapi: 3.1.0\napiKey: sk-live-SECRET\npaths: {a: 1\n'
  return within({ [manifestFile]: secretManifest, 'specs/desk.yaml': secretSpec }, async (root) => {
    const project = await loadProject(root)
    const manifest = thrown(() => project.manifest('solo'), 'invalid-manifest')
    const spec = thrown(
      () => readSpec(root, 'desk', 'specs/desk.yaml'),
      'connector-spec-unreadable',
    )
    for (const error of [manifest, spec]) {
      assert.ok(error.cause instanceof YAMLParseError)
      for (const text of chainOf(error)) {
        assert.equal(text.includes('SECRET'), false, text)
        assert.equal(text.includes('[a, b'), false, text)
        assert.equal(text.includes('{a: 1'), false, text)
      }
    }
  })
})

void test('AC-3: an alias with no anchor names the file, line and column and echoes no source text', () => {
  const aliasManifest = 'agent: solo\nsteps:\n  - *sk-live-SECRET\n'
  const aliasSpec = 'openapi: 3.1.0\npaths:\n  /a: *sk-live-SECRET\n'
  return within({ [manifestFile]: aliasManifest, 'specs/desk.yaml': aliasSpec }, async (root) => {
    const project = await loadProject(root)
    const manifest = thrown(() => project.manifest('solo'), 'invalid-manifest')
    const spec = thrown(
      () => readSpec(root, 'desk', 'specs/desk.yaml'),
      'connector-spec-unreadable',
    )
    assert.ok(manifest.message.includes(`${manifestFile} `), manifest.message)
    assert.ok(spec.message.includes('specs/desk.yaml '), spec.message)
    assert.match(manifest.message, /does not parse as YAML at line 3, column 5\b/)
    assert.match(spec.message, /does not parse as YAML at line 3, column 7\b/)
    for (const error of [manifest, spec]) {
      assert.ok(error.cause instanceof YAMLParseError)
      for (const text of chainOf(error)) assert.equal(text.includes('SECRET'), false, text)
    }
  })
})

void test('AC-12: a throw from the YAML parser that is not a YAMLParseError is refused without the document', () => {
  const body = {
    toString: (): string => {
      throw new RangeError('secret: the document body')
    },
  }
  let problem = ''
  let cause: YAMLParseError | undefined
  assert.throws(
    () =>
      yamlOf(body as unknown as string, (why, parseError) => {
        problem = why
        cause = parseError
        return new BuildError('invalid-manifest', why)
      }),
    BuildError,
  )
  assert.match(problem, /TypeError/)
  assert.equal(problem.includes('secret'), false)
  assert.ok(cause instanceof YAMLParseError)
  assert.equal(cause.message.includes('secret'), false)
})
