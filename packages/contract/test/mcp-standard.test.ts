import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { pathToFileURL } from 'node:url'

const contract = join(import.meta.dirname, '..')
const repo = join(contract, '../..')
const mcp = join(repo, 'packages/mcp')

interface Standard {
  RULES: { rules: unknown[] }
  NAMES: unknown
  TOOL_NAMES: readonly string[]
  conformanceProblems: (snapshot: unknown) => unknown[]
  outputShapeOf: (reference: string) => unknown
}

const JSON_FILES = ['output-schemas.json', 'rules.json', 'tool-names.json']
const temp: string[] = []
after(() => {
  for (const dir of temp) rmSync(dir, { recursive: true, force: true })
})

/** The contract package as the packer ships it, written to a tarball and unpacked in a folder outside the repo. */
const unpacked = async (): Promise<{ root: string; files: string[] }> => {
  const packer = (await import(
    pathToFileURL(join(repo, 'scripts/contract-pack/tarball.mjs')).href
  )) as { tarball: (dir: string) => Buffer }
  const dir = mkdtempSync(join(tmpdir(), 'baori-mcp-standard-'))
  temp.push(dir)
  const file = join(dir, 'contract.tgz')
  writeFileSync(file, packer.tarball(contract))
  const out = join(dir, 'out')
  mkdirSync(out)
  execFileSync('tar', ['-xzf', file, '-C', out])
  const root = join(out, 'package')
  const walk = (path: string): string[] =>
    readdirSync(join(root, path), { withFileTypes: true }).flatMap((entry) =>
      entry.isDirectory() ? walk(`${path}/${entry.name}`) : [`${path}/${entry.name}`],
    )
  return { root, files: walk('.').map((file) => file.replace(/^\.\//u, '')) }
}

const loadStandard = async (root: string): Promise<Standard> =>
  (await import(pathToFileURL(join(root, 'dist/mcp-standard/index.js')).href)) as Standard

const handshake = (): unknown =>
  JSON.parse(readFileSync(join(repo, 'test/__fixtures__/paqad-stand-in/handshake.json'), 'utf8'))

// @obligation AC-24 MS-31
void test('AC-24 (MS-31): the contract tarball holds the three standard JSON files and dist/mcp-standard, and exports ./mcp-standard', async () => {
  const { files, root } = await unpacked()
  for (const name of JSON_FILES) assert.ok(files.includes(`mcp-standard/${name}`), name)
  assert.ok(files.includes('dist/mcp-standard/index.js'))
  assert.ok(files.includes('dist/mcp-standard/index.d.ts'))
  const manifest = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as {
    exports: Record<string, { types: string; import: string }>
    files: string[]
  }
  assert.deepEqual(manifest.exports['./mcp-standard'], {
    types: './dist/mcp-standard/index.d.ts',
    import: './dist/mcp-standard/index.js',
  })
  assert.ok(manifest.files.includes('mcp-standard'))
})

// @obligation AC-25 MS-30
void test('AC-25 (MS-30): the standard loads from an unpacked tarball outside the repo and the stand-in handshake has no problems', async () => {
  const { root } = await unpacked()
  assert.ok(!root.startsWith(repo))
  const standard = await loadStandard(root)
  assert.ok(standard.RULES.rules.length >= 8)
  assert.ok(standard.TOOL_NAMES.length > 0)
  assert.ok(standard.NAMES !== undefined)
  assert.deepEqual(standard.conformanceProblems(handshake()), [])
})

// What @baori/mcp re-exports is what the packed module reads: the same rules and the same names.
// @obligation AC-26 MS-32
void test('AC-26 (MS-32): the JSON @baori/mcp loads is byte identical to the packed JSON and mcp holds no copy', async () => {
  const { root } = await unpacked()
  for (const name of JSON_FILES) {
    const packed = readFileSync(join(root, 'mcp-standard', name))
    assert.ok(packed.equals(readFileSync(join(contract, 'mcp-standard', name))), name)
  }
  const left = readdirSync(join(mcp, 'src'), { recursive: true }).filter((name) =>
    String(name).endsWith('.json'),
  )
  assert.deepEqual(left, [])
  const viaMcp = (await import(pathToFileURL(join(mcp, 'dist/index.js')).href)) as Standard
  const packed = await loadStandard(root)
  assert.deepEqual(viaMcp.RULES, packed.RULES)
  assert.deepEqual(viaMcp.TOOL_NAMES, packed.TOOL_NAMES)
})

// @obligation AC-27
void test('AC-27: the standard loads from src, from dist and from an unpacked tarball by a path inside the package', async () => {
  const source = readFileSync(join(contract, 'src/mcp-standard/standard.ts'), 'utf8')
  assert.ok(source.includes('../../mcp-standard/'))
  const { root } = await unpacked()
  const fromDist = await loadStandard(contract)
  const fromPack = await loadStandard(root)
  assert.deepEqual(fromDist.RULES, fromPack.RULES)
  assert.deepEqual(fromDist.TOOL_NAMES, fromPack.TOOL_NAMES)
  const schemas = JSON.parse(
    readFileSync(join(contract, 'mcp-standard/output-schemas.json'), 'utf8'),
  ) as Record<string, unknown>
  const first = Object.keys(schemas)[0] ?? ''
  assert.notEqual(fromPack.outputShapeOf(first), undefined)
  for (const dir of [join(contract, 'src'), join(mcp, 'src'), join(mcp, 'test')]) {
    for (const name of readdirSync(dir, { recursive: true })) {
      if (!/\.(ts|js)$/u.test(String(name))) continue
      const text = readFileSync(join(dir, String(name)), 'utf8')
      assert.ok(!text.includes('../../src/standard'), String(name))
    }
  }
})

// @obligation AC-28
void test('AC-28: the packed package list is still contract, signer, view and tokens', () => {
  const script = readFileSync(join(repo, 'scripts/contract-pack.mjs'), 'utf8')
  const list = /export const PACKAGES = \[([^\]]*)\]/u.exec(script)?.[1] ?? ''
  assert.deepEqual(
    list.split(',').map((item) => item.trim().replace(/'/gu, '')),
    ['packages/contract', 'packages/signer', 'packages/view', 'packages/tokens'],
  )
})

// @obligation AC-30 MS-33
void test('AC-30 (MS-33): @baori/mcp depends on the contract and re-exports the standard from it', () => {
  const manifest = JSON.parse(readFileSync(join(mcp, 'package.json'), 'utf8')) as {
    dependencies: Record<string, string>
  }
  assert.ok('@baori/contract' in manifest.dependencies)
  const index = readFileSync(join(mcp, 'src/index.ts'), 'utf8')
  assert.match(index, /from '@baori\/contract\/mcp-standard'/u)
  assert.ok(!index.includes("from './standard/"))
})

// @obligation AC-31
void test('AC-31: the standard reads only fixed names inside its own package and no export takes a path', () => {
  const dir = join(contract, 'src/mcp-standard')
  const reads: string[] = []
  for (const name of readdirSync(dir)) {
    const text = readFileSync(join(dir, name), 'utf8')
    for (const match of text.matchAll(/readFileSync\(([^,)]*)/gu))
      reads.push(`${name}: ${match[1] ?? ''}`)
    assert.ok(!/export (async )?function \w+\([^)]*\b(path|file|dir)\b/u.test(text), name)
    assert.ok(!/export const \w+ = \([^)]*\b(path|file|dir)\b/u.test(text), name)
  }
  assert.equal(reads.length, 1)
  assert.match(reads[0] ?? '', /^standard\.ts: new URL/u)
  const standard = readFileSync(join(dir, 'standard.ts'), 'utf8')
  assert.ok(!standard.includes('export const dataOf'))
  for (const call of standard.matchAll(/dataOf\('([^']+)'\)/gu)) {
    assert.ok(JSON_FILES.includes(call[1] ?? ''), call[1])
  }
})

// @obligation AC-32
void test('AC-32: the standard has no version of its own, it is the contract version', () => {
  const manifest = JSON.parse(readFileSync(join(contract, 'package.json'), 'utf8')) as {
    version: string
  }
  assert.match(manifest.version, /^\d+\.\d+\.\d+$/u)
  const rules = JSON.parse(
    readFileSync(join(contract, 'mcp-standard/rules.json'), 'utf8'),
  ) as object
  assert.ok(!('version' in rules))
  const index = readFileSync(join(contract, 'src/mcp-standard/index.ts'), 'utf8')
  assert.ok(!index.includes('VERSION'))
})
