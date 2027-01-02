import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { main } from '../src/cli/main.js'
import { connectorFindings } from '../src/connector/index.js'
import { keep } from './cli-support.js'
import { within } from './config-support.js'

const files = (folder: string): string[] =>
  readdirSync(folder, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => entry.name)
    .sort()

void test('AC-46: make:connector writes a package under its own folder that passes the suite as written', () =>
  within({}, async (root) => {
    const io = keep(root)
    assert.equal(await main(['make:connector', 'help-desk'], io), 0)
    assert.deepEqual(readdirSync(root), ['connector-help-desk'])
    const folder = join(root, 'connector-help-desk')
    assert.deepEqual(files(folder), [
      'README.md',
      'conformance.test.js',
      'fake.js',
      'index.d.ts',
      'index.js',
      'openapi.json',
      'package.json',
    ])
    assert.deepEqual(await connectorFindings(folder), [])
    assert.deepEqual(io.lines, [
      'Wrote the connector package @baori/connector-help-desk to connector-help-desk/, with ' +
        'one example tool.',
      'Run the connector suite on it: npm test --prefix connector-help-desk',
    ])
    const suite = readFileSync(join(folder, 'test/conformance.test.js'), 'utf8')
    assert.match(suite, /import \{ connectorSuite \} from 'baori\/connector'/u)
    const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
      scripts: unknown
      baori: { env: unknown }
    }
    assert.deepEqual(manifest.scripts, { test: 'node --test' })
    assert.deepEqual(manifest.baori.env, ['HELP_DESK_API_KEY'])
  }))

void test('AC-46: a scope gives the name a package outside this repository has, and it passes too', () =>
  within({}, async (root) => {
    const io = keep(root)
    assert.equal(await main(['make:connector', 'crm', '--scope', 'acme'], io), 0)
    const folder = join(root, 'connector-crm')
    assert.match(io.lines[0] ?? '', /@acme\/baori-connector-crm to connector-crm\//u)
    assert.deepEqual(await connectorFindings(folder), [])
  }))

void test('AC-46: a name already taken, an empty name and a name no package can have refuse and write nothing', () =>
  within({ 'connector-taken/keep.txt': 'mine' }, async (root) => {
    const refused: readonly (readonly [string[], RegExp])[] = [
      [['taken'], /^The folder connector-taken is already here, and baori make:connector never/u],
      [[], /^"" cannot be the name of a connector package\. A connector name is in kebab-case/u],
      [[''], /^"" cannot be the name of a connector package/u],
      [['Help Desk'], /^"Help Desk" cannot be the name of a connector package/u],
      [['a--b'], /^"a--b" cannot be the name/u],
      [['../up'], /^"\.\.\/up" cannot be the name/u],
      [['crm', '--scope', 'Acme!'], /^"Acme!" cannot be the scope of a connector package/u],
      [['crm', 'more'], /^baori make:connector takes one name\. Run baori make:connector/u],
      [
        ['crm', '--force'],
        /^baori make:connector takes a name, --scope, --from, --only and --mcp only\. Run/u,
      ],
    ]
    for (const [args, sentence] of refused) {
      const io = keep(root)
      assert.equal(await main(['make:connector', ...args], io), 1)
      assert.match(io.errors[0] ?? '', sentence)
      assert.deepEqual(io.lines, [])
    }
    assert.deepEqual(readdirSync(root), ['connector-taken'])
    assert.deepEqual(readdirSync(join(root, 'connector-taken')), ['keep.txt'])
    assert.equal(existsSync(join(root, '..', 'up')), false)
  }))

void test('AC-11: with --scope the package gets a CI workflow pinning Node 25 and this exact baori, with no secret', () =>
  within({}, async (root) => {
    assert.equal(await main(['make:connector', 'notes', '--scope', 'acme'], keep(root)), 0)
    const folder = join(root, 'connector-notes')
    const workflow = readFileSync(join(folder, '.github/workflows/baori-suite.yml'), 'utf8')
    assert.match(workflow, /node-version: 26\n/u)
    assert.match(workflow, /run: npm test\n/u)
    assert.match(workflow, /permissions:\n {2}contents: read\n/u)
    assert.doesNotMatch(workflow, /secrets|_KEY|_TOKEN|pull_request_target/u)
    const own = JSON.parse(readFileSync(join(import.meta.dirname, '../package.json'), 'utf8')) as {
      version: string
    }
    const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
      devDependencies: Record<string, string>
      dependencies: Record<string, string>
      engines: Record<string, string>
    }
    assert.deepEqual(manifest.engines, { node: '>=26' })
    assert.equal(manifest.devDependencies.baori, own.version)
    assert.match(own.version, /^\d+\.\d+\.\d+$/u)
    assert.equal(manifest.dependencies['@baori/contract'], own.version)
  }))

void test('AC-11: without --scope no workflow file is written and baori is not pinned', () =>
  within({}, async (root) => {
    assert.equal(await main(['make:connector', 'notes'], keep(root)), 0)
    assert.equal(existsSync(join(root, 'connector-notes/.github')), false)
    const manifest = readFileSync(join(root, 'connector-notes/package.json'), 'utf8')
    assert.match(manifest, /"baori": "\*"/u)
  }))
