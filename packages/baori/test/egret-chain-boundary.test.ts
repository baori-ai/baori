import assert from 'node:assert/strict'
import { readdirSync, readFileSync, rmSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { inspect } from 'node:util'

import { testKeySigner } from '@baori/signer'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { policySendCommand, policySendFlagsOf } from '../src/cli/policy/send-command.js'
import { keep } from './cli-support.js'
import { laptopAt, projectIn, tempFolder } from '../../signer/test/signer-support.js'
import { bundleOf, noCi, runtime, scratchProject } from './egret/policy-send-support.js'
import { commandSeams, shopProject } from './release/release-projects.js'

const here = import.meta.dirname
const repo = join(here, '..', '..', '..')

const sourceFiles = (folder: string): string[] =>
  readdirSync(folder, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile() && /\.(ts|go|json)$/u.test(entry.name))
    .map((entry) => join(entry.parentPath, entry.name))

/** Words that name a key path, key bytes, a sign-in code or a fingerprint. */
const secretShapes = [
  /-----BEGIN/u,
  /PRIVATE KEY/u,
  /fingerprint/iu,
  /key[_-]?path/iu,
  /sign-?in[_ -]?code/iu,
]

const assertClean = (text: string, label: string, paths: readonly string[] = []): void => {
  for (const shape of secretShapes)
    assert.ok(!shape.test(text), `${label} matches ${String(shape)}`)
  for (const path of paths) assert.ok(!text.includes(path), `${label} names ${path}`)
}

// @obligation AC-69
void test('AC-69: the release output names no key path, key bytes, sign-in code or fingerprint', async () => {
  const scratch = shopProject()
  try {
    const io = keep(scratch.root)
    await releaseCommand(
      { target: 'source', sign: 'test', environment: 'staging' },
      io,
      commandSeams(scratch),
    )
    assert.ok(io.lines.length > 0)
    assertClean([...io.lines, ...io.errors].join('\n'), 'release output', [
      scratch.policy,
      scratch.key.publicDer,
    ])
  } finally {
    scratch.drop()
  }
})

// @obligation AC-69
void test('AC-69: the signer prints and serialises with no key path or key bytes', async () => {
  const home = await tempFolder()
  try {
    const signer = await testKeySigner(await projectIn(home), laptopAt(home))
    const shown = [JSON.stringify(signer), inspect(signer, { showHidden: false, depth: 4 })].join(
      '\n',
    )
    assertClean(shown, 'signer output', [home])
    assert.ok(!('publicKeyPem' in JSON.parse(JSON.stringify(signer))))
  } finally {
    rmSync(home, { recursive: true, force: true })
  }
})

// @obligation AC-69
void test('AC-69: the policy:send output names no key path, key bytes, sign-in code or fingerprint', async () => {
  const scratch = scratchProject()
  const server = await runtime([[201, '{}']])
  try {
    await bundleOf(scratch)
    const io = keep(scratch.root)
    await policySendCommand(policySendFlagsOf(['--to', server.address]), io, { env: noCi })
    assert.ok(io.lines.length > 0)
    assertClean([...io.lines, ...io.errors].join('\n'), 'policy:send output', [
      scratch.key.publicDer,
    ])
  } finally {
    await server.close()
    scratch.drop()
  }
})

// @obligation AC-69
void test('AC-69: the MCP server of the runtime takes and gives no key path, key bytes, sign-in code or fingerprint', () => {
  const files = sourceFiles(join(repo, 'runtime', 'internal', 'mcp')).filter(
    (file) => file.endsWith('.go') && !file.endsWith('_test.go'),
  )
  assert.ok(files.length > 0)
  for (const file of files) assertClean(readFileSync(file, 'utf8'), file)
})

// A bare package specifier naming paqad or egret; a specifier starting with . or / is a file of the package itself.
function importsPaqadOrEgret(text: string): boolean {
  return /(from|import|require\()\s*['"](?![./])[^'"]*(paqad|egret)[^'"]*['"]/iu.test(text)
}

// @obligation AC-69
void test('AC-69: the boundary check refuses a bare paqad or egret import and allows a relative path inside Baori', () => {
  for (const line of [
    "import x from 'paqad-ai'",
    "import { y } from 'paqad-ai/cli'",
    "import z from '@eliyce/paqad'",
    "import e from 'egret-cli'",
    "const w = require('paqad-ai')",
    "import 'egret-cli'",
  ])
    assert.ok(importsPaqadOrEgret(line), line)
  for (const line of [
    "import { a } from './paqad/estimate-line.js'",
    "import { b } from '../band/paqad/x.js'",
    "import c from '/abs/egret/file.js'",
    "import d from 'node:fs'",
  ])
    assert.ok(!importsPaqadOrEgret(line), line)
})

// @obligation AC-69
void test('AC-69: no runtime module imports Paqad or Egret', () => {
  for (const folder of ['baori', 'contract', 'brain', 'stream-client']) {
    for (const file of sourceFiles(join(repo, 'packages', folder, 'src')).filter((one) =>
      one.endsWith('.ts'),
    ))
      assert.ok(!importsPaqadOrEgret(readFileSync(file, 'utf8')), `${file} imports Paqad or Egret`)
  }
  const goFiles = [
    ...sourceFiles(join(repo, 'runtime', 'internal', 'mcp')),
    ...sourceFiles(join(repo, 'runtime', 'internal', 'engine')),
    ...sourceFiles(join(repo, 'runtime', 'internal', 'server')),
  ].filter((file) => file.endsWith('.go') && !file.endsWith('_test.go'))
  for (const file of goFiles)
    assert.ok(!/"[^"]*internal\/egret[^"]*"/u.test(readFileSync(file, 'utf8')), file)
  for (const name of ['baori', 'contract', 'brain', 'stream-client']) {
    const manifest = readFileSync(join(repo, 'packages', name, 'package.json'), 'utf8')
    assert.ok(
      !/"[^"]*(paqad|egret)[^"]*"\s*:/iu.test(manifest),
      `${name} depends on Paqad or Egret`,
    )
  }
})
